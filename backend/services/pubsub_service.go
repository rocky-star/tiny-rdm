package services

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"
	"tinyrdm/backend/types"

	"github.com/redis/go-redis/v9"
)

type pubsubItem struct {
	client    redis.UniversalClient
	pubsub    *redis.PubSub
	closeCh   chan struct{}
	closeOnce sync.Once
	eventName string
}

func (p *pubsubItem) stop() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		if p.closeCh != nil {
			close(p.closeCh)
		}
		if p.pubsub != nil {
			p.pubsub.Close()
		}
		if p.client != nil {
			p.client.Close()
		}
	})
}

type subMessage struct {
	Timestamp int64  `json:"timestamp"`
	Channel   string `json:"channel"`
	Message   string `json:"message"`
}

type pubsubService struct {
	ctx       context.Context
	ctxCancel context.CancelFunc
	mutex     sync.Mutex
	items     map[string]*pubsubItem
}

var pubsub *pubsubService
var oncePubsub sync.Once

func Pubsub() *pubsubService {
	oncePubsub.Do(func() {
		pubsub = &pubsubService{
			items: map[string]*pubsubItem{},
		}
	})
	return pubsub
}

func (p *pubsubService) createClient(server string) (redis.UniversalClient, error) {
	conf := Connection().getConnection(server)
	if conf == nil {
		return nil, fmt.Errorf("no connection profile named: %s", server)
	}
	return Connection().createRedisClient(conf.ConnectionConfig)
}

func (p *pubsubService) Start(ctx context.Context) {
	p.ctx, p.ctxCancel = context.WithCancel(ctx)
}

// Publish publish message to channel
func (p *pubsubService) Publish(server, channel, payload string) (resp types.JSResp) {
	rdb, err := Browser().getRedisClient(server, -1)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	var received int64
	received, err = rdb.client.Publish(p.ctx, channel, payload).Result()
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	resp.Success = true
	resp.Data = struct {
		Received int64 `json:"received"`
	}{
		Received: received,
	}
	return
}

// StartSubscribe start to subscribe a channel
func (p *pubsubService) StartSubscribe(server string) (resp types.JSResp) {
	client, err := p.createClient(server)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	item := &pubsubItem{
		client:    client,
		closeCh:   make(chan struct{}),
		eventName: "sub:" + strconv.Itoa(int(time.Now().Unix())),
		pubsub:    client.PSubscribe(ctx, "*"),
	}

	p.mutex.Lock()
	oldItem := p.items[server]
	p.items[server] = item
	p.mutex.Unlock()

	if oldItem != nil {
		oldItem.stop()
	}

	go p.processSubscribe(ctx, item.pubsub.Channel(), item.closeCh, item.eventName)
	resp.Success = true
	resp.Data = struct {
		EventName string `json:"eventName"`
	}{
		EventName: item.eventName,
	}
	return
}

func (p *pubsubService) processSubscribe(ctx context.Context, ch <-chan *redis.Message, closeCh <-chan struct{}, eventName string) {
	cache := make([]subMessage, 0, 1000)
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	flush := func() {
		if len(cache) > 0 {
			batch := cache
			cache = make([]subMessage, 0, 1000)
			EventsEmit(ctx, eventName, batch)
		}
	}

	for {
		select {
		case data, ok := <-ch:
			if !ok {
				flush()
				return
			}
			if data == nil {
				continue
			}
			cache = append(cache, subMessage{
				Timestamp: time.Now().UnixMilli(),
				Channel:   data.Channel,
				Message:   data.Payload,
			})
			if len(cache) > 300 {
				flush()
			}

		case <-ticker.C:
			flush()

		case <-closeCh:
			// subscribe stopped
			return

		case <-ctx.Done():
			return
		}
	}
}

// StopSubscribe stop subscribe by server name
func (p *pubsubService) StopSubscribe(server string) (resp types.JSResp) {
	p.mutex.Lock()
	item, ok := p.items[server]
	if ok {
		delete(p.items, server)
	}
	p.mutex.Unlock()

	if ok {
		item.stop()
	}
	resp.Success = true
	return
}

// StopAll stop all subscribe
func (p *pubsubService) StopAll() {
	if p.ctxCancel != nil {
		p.ctxCancel()
	}

	p.mutex.Lock()
	items := p.items
	p.items = map[string]*pubsubItem{}
	p.mutex.Unlock()

	for _, item := range items {
		item.stop()
	}
}

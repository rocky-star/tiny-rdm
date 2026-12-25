package services

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
	"tinyrdm/backend/types"

	"github.com/redis/go-redis/v9"
)

type monitorItem struct {
	client    *redis.Client
	cmd       *redis.MonitorCmd
	ch        chan string
	closeCh   chan struct{}
	closeOnce sync.Once
	eventName string
}

func (m *monitorItem) stop() {
	if m == nil {
		return
	}
	m.closeOnce.Do(func() {
		if m.closeCh != nil {
			close(m.closeCh)
		}
		if m.client != nil {
			m.client.Close()
		}
	})
}

type monitorService struct {
	ctx       context.Context
	ctxCancel context.CancelFunc
	mutex     sync.Mutex
	items     map[string]*monitorItem
}

var monitor *monitorService
var onceMonitor sync.Once

func Monitor() *monitorService {
	onceMonitor.Do(func() {
		monitor = &monitorService{
			items: map[string]*monitorItem{},
		}
	})
	return monitor
}

func (c *monitorService) createClient(server string) (*redis.Client, error) {
	conf := Connection().getConnection(server)
	if conf == nil {
		return nil, fmt.Errorf("no connection profile named: %s", server)
	}
	uniClient, err := Connection().createRedisClient(conf.ConnectionConfig)
	if err != nil {
		return nil, err
	}
	client, ok := uniClient.(*redis.Client)
	if !ok {
		uniClient.Close()
		return nil, errors.New("create redis client fail")
	}
	return client, nil
}

func (c *monitorService) Start(ctx context.Context) {
	c.ctx, c.ctxCancel = context.WithCancel(ctx)
}

// StartMonitor start a monitor by server name
func (c *monitorService) StartMonitor(server string) (resp types.JSResp) {
	client, err := c.createClient(server)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	item := &monitorItem{
		client:    client,
		ch:        make(chan string, 256),
		closeCh:   make(chan struct{}),
		eventName: "monitor:" + strconv.Itoa(int(time.Now().Unix())),
	}
	item.cmd = item.client.Monitor(ctx, item.ch)
	item.cmd.Start()

	c.mutex.Lock()
	oldItem := c.items[server]
	c.items[server] = item
	c.mutex.Unlock()

	if oldItem != nil {
		oldItem.stop()
	}

	go c.processMonitor(ctx, item.ch, item.closeCh, item.cmd, item.eventName)
	resp.Success = true
	resp.Data = struct {
		EventName string `json:"eventName"`
	}{
		EventName: item.eventName,
	}
	return
}

func (c *monitorService) processMonitor(ctx context.Context, ch <-chan string, closeCh <-chan struct{}, cmd *redis.MonitorCmd, eventName string) {
	cache := make([]string, 0, 1000)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	flush := func() {
		if len(cache) > 0 {
			batch := cache
			cache = make([]string, 0, 1000)
			EventsEmit(ctx, eventName, batch)
		}
	}

	stopCmd := func() {
		if cmd != nil {
			cmd.Stop()
		}
	}

	for {
		select {
		case data, ok := <-ch:
			if !ok {
				flush()
				stopCmd()
				return
			}
			if data != "OK" {
				cache = append(cache, data)
				if len(cache) > 300 {
					flush()
				}
			}

		case <-ticker.C:
			flush()

		case <-closeCh:
			// monitor stopped
			stopCmd()
			return

		case <-ctx.Done():
			stopCmd()
			return
		}
	}
}

// StopMonitor stop monitor by server name
func (c *monitorService) StopMonitor(server string) (resp types.JSResp) {
	c.mutex.Lock()
	item, ok := c.items[server]
	if ok {
		delete(c.items, server)
	}
	c.mutex.Unlock()

	if ok {
		item.stop()
	}
	resp.Success = true
	return
}

// StopAll stop all monitor
func (c *monitorService) StopAll() {
	if c.ctxCancel != nil {
		c.ctxCancel()
	}

	c.mutex.Lock()
	items := c.items
	c.items = map[string]*monitorItem{}
	c.mutex.Unlock()

	for _, item := range items {
		item.stop()
	}
}

func (c *monitorService) ExportLog(logs []string) (resp types.JSResp) {
	filepath, err := SaveFileDialog(c.ctx, SaveDialogOptions{
		ShowHiddenFiles: false,
		DefaultFilename: fmt.Sprintf("monitor_log_%s.txt", time.Now().Format("20060102150405")),
		Filters: []FileFilter{
			{Pattern: "*.txt"},
		},
	})
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	file, err := os.Create(filepath)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, line := range logs {
		_, _ = writer.WriteString(line + "\n")
	}
	writer.Flush()

	resp.Success = true
	return
}

package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"tinyrdm/backend/types"
	sliceutil "tinyrdm/backend/utils/slice"
	strutil "tinyrdm/backend/utils/string"

	"github.com/redis/go-redis/v9"
)

type cliService struct {
	ctx        context.Context
	ctxCancel  context.CancelFunc
	mutex      sync.Mutex
	clients    map[string]redis.UniversalClient
	selectedDB map[string]int
}

type cliOutput struct {
	Null    bool     `json:"null,omitempty"`    // output content is null
	Content []string `json:"content,omitempty"` // output content
	Prompt  string   `json:"prompt,omitempty"`  // new line prompt, empty if not ready to input
}

var cli *cliService
var onceCli sync.Once

func Cli() *cliService {
	onceCli.Do(func() {
		cli = &cliService{
			clients:    map[string]redis.UniversalClient{},
			selectedDB: map[string]int{},
		}
	})
	return cli
}

func (c *cliService) getSelectedDB(server string) int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.selectedDB[server]
}

func (c *cliService) setSelectedDB(server string, db int) {
	c.mutex.Lock()
	c.selectedDB[server] = db
	c.mutex.Unlock()
}

func (c *cliService) runCommand(server, data string) {
	if cmds := strutil.SplitCmd(data); len(cmds) > 0 && len(cmds[0]) > 0 {
		if client, err := c.getRedisClient(server); err == nil {
			args := sliceutil.Map(cmds, func(i int) any {
				return cmds[i]
			})
			if result, err := client.Do(c.ctx, args...).Result(); err == nil || errors.Is(err, redis.Nil) {
				if strings.ToLower(cmds[0]) == "select" && len(cmds) > 1 {
					// switch database
					if db, ok := strutil.AnyToInt(cmds[1]); ok {
						c.setSelectedDB(server, db)
					}
				}

				c.echo(server, result, true)
			} else {
				c.echoError(server, err.Error())
			}
			return
		}
	}

	c.echoReady(server)
}

func (c *cliService) echo(server string, data any, newLineReady bool) {
	var output cliOutput
	if data != nil {
		str := strutil.AnyToString(data, "", 0)
		output.Content = strings.Split(str, "\n")
	}
	if newLineReady {
		output.Prompt = fmt.Sprintf("%s:db%d> ", server, c.getSelectedDB(server))
	}
	EventsEmit(c.ctx, "cmd:output:"+server, output)
}

func (c *cliService) echoReady(server string) {
	c.echo(server, "", true)
}

func (c *cliService) echoError(server, data string) {
	c.echo(server, "\x1b[31m"+data+"\x1b[0m", true)
}

func (c *cliService) getRedisClient(server string) (redis.UniversalClient, error) {
	c.mutex.Lock()
	client, ok := c.clients[server]
	c.mutex.Unlock()
	if ok {
		return client, nil
	}

	conf := Connection().getConnection(server)
	if conf == nil {
		return nil, fmt.Errorf("no connection profile named: %s", server)
	}
	newClient, err := Connection().createRedisClient(conf.ConnectionConfig)
	if err != nil {
		return nil, err
	}

	c.mutex.Lock()
	if existing, exists := c.clients[server]; exists {
		c.mutex.Unlock()
		newClient.Close()
		return existing, nil
	}
	c.clients[server] = newClient
	c.mutex.Unlock()
	return newClient, nil
}

func (c *cliService) Start(ctx context.Context) {
	c.ctx, c.ctxCancel = context.WithCancel(ctx)
}

// StartCli start a cli session
func (c *cliService) StartCli(server string, db int) (resp types.JSResp) {
	client, err := c.getRedisClient(server)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	client.Do(c.ctx, "select", db)
	c.setSelectedDB(server, db)

	// monitor input
	EventsOn(c.ctx, "cmd:input:"+server, func(data ...interface{}) {
		if len(data) > 0 {
			if str, ok := data[0].(string); ok {
				c.runCommand(server, str)
				return
			}
		}
		c.echoReady(server)
	})

	// echo prefix
	c.echoReady(server)
	resp.Success = true
	return
}

// CloseCli close cli session
func (c *cliService) CloseCli(server string) (resp types.JSResp) {
	c.mutex.Lock()
	client, ok := c.clients[server]
	if ok {
		delete(c.clients, server)
		delete(c.selectedDB, server)
	}
	c.mutex.Unlock()

	if ok && client != nil {
		client.Close()
	}
	EventsOff(c.ctx, "cmd:input:"+server)
	resp.Success = true
	return
}

// CloseAll close all cli sessions
func (c *cliService) CloseAll() {
	if c.ctxCancel != nil {
		c.ctxCancel()
	}

	c.mutex.Lock()
	clients := c.clients
	c.clients = map[string]redis.UniversalClient{}
	c.selectedDB = map[string]int{}
	c.mutex.Unlock()

	for server, client := range clients {
		if client != nil {
			client.Close()
		}
		EventsOff(c.ctx, "cmd:input:"+server)
	}
}

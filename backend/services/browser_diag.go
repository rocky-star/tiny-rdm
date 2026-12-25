package services

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"sync"
	"tinyrdm/backend/types"
	sliceutil "tinyrdm/backend/utils/slice"

	"github.com/redis/go-redis/v9"
)

type slowLogItem struct {
	Timestamp int64  `json:"timestamp"`
	Client    string `json:"client"`
	Addr      string `json:"addr"`
	Cmd       string `json:"cmd"`
	Cost      int64  `json:"cost"`
}

func (b *browserService) appendCmdHistory(item cmdHistoryItem) {
	b.cmdHistoryMu.Lock()
	b.cmdHistory = append(b.cmdHistory, item)
	if len(b.cmdHistory) > maxCmdHistorySize {
		copy(b.cmdHistory, b.cmdHistory[len(b.cmdHistory)-maxCmdHistorySize:])
		b.cmdHistory = b.cmdHistory[:maxCmdHistorySize]
	}
	b.cmdHistoryMu.Unlock()
}

// GetCmdHistory get redis command history
func (b *browserService) GetCmdHistory(pageNo, pageSize int) (resp types.JSResp) {
	b.cmdHistoryMu.RLock()
	total := len(b.cmdHistory)
	var list []cmdHistoryItem
	var retPageNo, retPageSize int
	if pageSize <= 0 || pageNo <= 0 {
		// return all history
		list = make([]cmdHistoryItem, total)
		copy(list, b.cmdHistory)
		retPageNo = 1
		retPageSize = -1
	} else {
		startIndex := total / pageSize * (pageNo - 1)
		if startIndex > total {
			startIndex = total
		}
		endIndex := min(startIndex+pageSize, total)
		list = make([]cmdHistoryItem, endIndex-startIndex)
		copy(list, b.cmdHistory[startIndex:endIndex])
		retPageNo = pageNo
		retPageSize = pageSize
	}
	b.cmdHistoryMu.RUnlock()

	resp.Success = true
	resp.Data = map[string]any{
		"list":     list,
		"pageNo":   retPageNo,
		"pageSize": retPageSize,
	}
	return
}

// CleanCmdHistory clean redis command history
func (b *browserService) CleanCmdHistory() (resp types.JSResp) {
	b.cmdHistoryMu.Lock()
	b.cmdHistory = []cmdHistoryItem{}
	b.cmdHistoryMu.Unlock()
	resp.Success = true
	return
}

// GetSlowLogs get slow log list
func (b *browserService) GetSlowLogs(server string, num int64) (resp types.JSResp) {
	item, err := b.getRedisClient(server, -1)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	num = max(1, num)

	client, ctx := item.client, item.ctx
	var logs []redis.SlowLog
	if cluster, ok := client.(*redis.ClusterClient); ok {
		// cluster mode
		var mu sync.Mutex
		err = cluster.ForEachShard(ctx, func(ctx context.Context, cli *redis.Client) error {
			if subLogs, _ := client.SlowLogGet(ctx, num).Result(); len(subLogs) > 0 {
				mu.Lock()
				logs = append(logs, subLogs...)
				mu.Unlock()
			}
			return nil
		})
	} else {
		logs, err = client.SlowLogGet(ctx, num).Result()
	}
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	sort.Slice(logs, func(i, j int) bool {
		return logs[i].Time.UnixMilli() > logs[j].Time.UnixMilli()
	})
	if len(logs) > int(num) {
		logs = logs[:num]
	}

	list := sliceutil.Map(logs, func(i int) slowLogItem {
		var name string
		var e error
		if name, e = url.QueryUnescape(logs[i].ClientName); e != nil {
			name = logs[i].ClientName
		}
		return slowLogItem{
			Timestamp: logs[i].Time.UnixMilli(),
			Client:    name,
			Addr:      logs[i].ClientAddr,
			Cmd:       sliceutil.JoinString(logs[i].Args, " "),
			Cost:      logs[i].Duration.Milliseconds(),
		}
	})

	resp.Success = true
	resp.Data = map[string]any{
		"list": list,
	}
	return
}

// GetClientList get all connected client info
func (b *browserService) GetClientList(server string) (resp types.JSResp) {
	item, err := b.getRedisClient(server, -1)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	parseContent := func(content string) []map[string]string {
		lines := strings.Split(content, "\n")
		list := make([]map[string]string, 0, len(lines))
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if len(line) > 0 {
				items := strings.Split(line, " ")
				itemKV := map[string]string{}
				for _, it := range items {
					kv := strings.SplitN(it, "=", 2)
					if len(kv) > 1 {
						itemKV[kv[0]] = kv[1]
					}
				}
				list = append(list, itemKV)
			}
		}
		return list
	}

	client, ctx := item.client, item.ctx
	var fullList []map[string]string
	var mutex sync.Mutex
	if cluster, ok := client.(*redis.ClusterClient); ok {
		cluster.ForEachMaster(ctx, func(ctx context.Context, cli *redis.Client) error {
			mutex.Lock()
			defer mutex.Unlock()
			fullList = append(fullList, parseContent(cli.ClientList(ctx).Val())...)
			return nil
		})
	} else {
		fullList = append(fullList, parseContent(client.ClientList(ctx).Val())...)
	}

	resp.Success = true
	resp.Data = map[string]any{
		"list": fullList,
	}
	return
}

package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"tinyrdm/backend/consts"
	"tinyrdm/backend/types"
	"tinyrdm/backend/utils/coll"
	maputil "tinyrdm/backend/utils/map"
	redis2 "tinyrdm/backend/utils/redis"
	sliceutil "tinyrdm/backend/utils/slice"

	"github.com/redis/go-redis/v9"
)

type entryCursor struct {
	DB      int
	Type    string
	Key     string
	Pattern string
	Cursor  uint64
	XLast   string // last stream pos
}

const maxCmdHistorySize = 10000

type connectionItem struct {
	client      redis.UniversalClient
	ctx         context.Context
	cancelFunc  context.CancelFunc
	cursorMu    sync.Mutex
	cursor      map[int]uint64      // current cursor of databases
	entryCursor map[int]entryCursor // current entry cursor of databases
	stepSize    int64
	db          int // current database index
}

func (c *connectionItem) close() {
	if c == nil {
		return
	}
	if c.cancelFunc != nil {
		c.cancelFunc()
	}
	if c.client != nil {
		c.client.Close()
	}
}

func (c *connectionItem) getCursor(db int) uint64 {
	c.cursorMu.Lock()
	defer c.cursorMu.Unlock()
	return c.cursor[db]
}

func (c *connectionItem) setCursor(db int, cursor uint64) {
	c.cursorMu.Lock()
	defer c.cursorMu.Unlock()
	if cursor == 0 {
		delete(c.cursor, db)
	} else {
		c.cursor[db] = cursor
	}
}

func (c *connectionItem) getEntryCursor(db int, key, matchPattern string) (uint64, string, bool) {
	c.cursorMu.Lock()
	defer c.cursorMu.Unlock()
	if entry, ok := c.entryCursor[db]; !ok || entry.Key != key || entry.Pattern != matchPattern {
		entry = entryCursor{
			DB:      db,
			Key:     key,
			Pattern: matchPattern,
			Cursor:  0,
		}
		c.entryCursor[db] = entry
		return 0, "", true
	} else {
		return entry.Cursor, entry.XLast, false
	}
}

func (c *connectionItem) setEntryCursor(db int, entry entryCursor) {
	c.cursorMu.Lock()
	defer c.cursorMu.Unlock()
	c.entryCursor[db] = entry
}

type convertCancelEntry struct {
	id     uint64
	cancel context.CancelFunc
}

type browserService struct {
	ctx            context.Context
	connMap        map[string]*connectionItem
	cmdHistoryMu   sync.RWMutex
	cmdHistory     []cmdHistoryItem
	mutex          sync.Mutex
	convertMu      sync.Mutex
	convertSeq     uint64
	convertCancels map[string]convertCancelEntry
}

var browser *browserService
var onceBrowser sync.Once

func Browser() *browserService {
	onceBrowser.Do(func() {
		browser = &browserService{
			connMap:        map[string]*connectionItem{},
			convertCancels: map[string]convertCancelEntry{},
		}
	})
	return browser
}

func (b *browserService) Start(ctx context.Context) {
	b.ctx = ctx
}

func (b *browserService) Stop() {
	b.mutex.Lock()
	conns := b.connMap
	b.connMap = map[string]*connectionItem{}
	b.mutex.Unlock()

	for _, item := range conns {
		item.close()
	}
}

// OpenConnection open redis server connection
func (b *browserService) OpenConnection(name string) (resp types.JSResp) {
	// get connection config
	selConn := Connection().getConnection(name)
	// correct last database index
	lastDB := selConn.LastDB
	if selConn.DBFilterType == "show" && !slices.Contains(selConn.DBFilterList, lastDB) {
		lastDB = selConn.DBFilterList[0]
	} else if selConn.DBFilterType == "hide" && slices.Contains(selConn.DBFilterList, lastDB) {
		lastDB = selConn.DBFilterList[0]
	}

	item, db, err := b.getRedisClient2(name, lastDB)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	if lastDB != db {
		lastDB = db
	}

	client, ctx := item.client, item.ctx
	var totaldb int
	if selConn.DBFilterType == "" || selConn.DBFilterType == "none" {
		// get total databases
		if config, err := client.ConfigGet(ctx, "databases").Result(); err == nil {
			if total, err := strconv.Atoi(config["databases"]); err == nil {
				totaldb = total
			}
		}
	}

	// parse all db, response content like below
	var dbs []types.ConnectionDB
	var clusterKeyCount int64
	cluster, isCluster := client.(*redis.ClusterClient)
	if isCluster {
		var keyCount atomic.Int64
		err = cluster.ForEachMaster(ctx, func(ctx context.Context, cli *redis.Client) error {
			if size, serr := cli.DBSize(ctx).Result(); serr != nil {
				return serr
			} else {
				keyCount.Add(size)
			}
			return nil
		})
		if err != nil {
			resp.Msg = "get db size error:" + err.Error()
			return
		}
		clusterKeyCount = keyCount.Load()

		// only one database in cluster mode
		dbs = []types.ConnectionDB{
			{
				Name:    "db0",
				Index:   0,
				MaxKeys: int(clusterKeyCount),
			},
		}
	} else {
		// get database info
		var res string
		info := map[string]map[string]string{}
		if res, err = client.Info(ctx, "keyspace").Result(); err == nil {
			info = b.parseInfo(res)
		}

		if totaldb <= 0 {
			// cannot retrieve the database count by "CONFIG GET databases", try to get max index from keyspace
			keyspace := info["Keyspace"]
			var db, maxDB int
			for dbName := range keyspace {
				if db, err = strconv.Atoi(strings.TrimLeft(dbName, "db")); err == nil {
					if maxDB < db {
						maxDB = db
					}
				}
			}
			totaldb = maxDB + 1
		}

		queryDB := func(idx int) types.ConnectionDB {
			dbName := "db" + strconv.Itoa(idx)
			dbInfoStr := info["Keyspace"][dbName]
			var alias string
			if selConn.Alias != nil {
				alias = selConn.Alias[idx]
			}
			if len(dbInfoStr) > 0 {
				dbInfo := b.parseDBItemInfo(dbInfoStr)
				return types.ConnectionDB{
					Name:    dbName,
					Alias:   alias,
					Index:   idx,
					MaxKeys: dbInfo["keys"],
					Expires: dbInfo["expires"],
					AvgTTL:  dbInfo["avg_ttl"],
				}
			} else {
				return types.ConnectionDB{
					Name:  dbName,
					Alias: alias,
					Index: idx,
				}
			}
		}

		switch selConn.DBFilterType {
		case "show":
			filterList := sliceutil.Unique(selConn.DBFilterList)
			for _, idx := range filterList {
				dbs = append(dbs, queryDB(idx))
			}
		case "hide":
			hiddenList := coll.NewSet(selConn.DBFilterList...)
			for idx := 0; idx < totaldb; idx++ {
				if !hiddenList.Contains(idx) {
					dbs = append(dbs, queryDB(idx))
				}
			}
		default:
			for idx := 0; idx < totaldb; idx++ {
				dbs = append(dbs, queryDB(idx))
			}
		}
	}

	// get redis server version
	var version string
	if res, err := client.Info(ctx, "server").Result(); err == nil || errors.Is(err, redis.Nil) {
		info := b.parseInfo(res)
		serverInfo := maputil.Get(info, "Server", map[string]string{})
		// Prefer valkey_version if present, fallback to redis_version
		version = maputil.Get(serverInfo, "valkey_version", "")
		if version == "" {
			version = maputil.Get(serverInfo, "redis_version", "1.0.0")
		}
	}

	resp.Success = true
	resp.Data = map[string]any{
		"db":      dbs,
		"view":    selConn.KeyView,
		"lastDB":  selConn.LastDB,
		"version": version,
	}
	return
}

// CloseConnection close redis server connection
func (b *browserService) CloseConnection(name string) (resp types.JSResp) {
	b.mutex.Lock()
	item, ok := b.connMap[name]
	if ok {
		delete(b.connMap, name)
	}
	b.mutex.Unlock()

	if ok {
		item.close()
	}
	resp.Success = true
	return
}

func (b *browserService) createRedisClient(ctx context.Context, selConn types.ConnectionConfig) (client redis.UniversalClient, err error) {
	hook := redis2.NewHook(selConn.Name, func(cmd string, cost int64) {
		now := time.Now()
		b.appendCmdHistory(cmdHistoryItem{
			Timestamp: now.UnixMilli(),
			Server:    selConn.Name,
			Cmd:       cmd,
			Cost:      cost,
		})
	})

	client, err = Connection().createRedisClient(selConn)
	if err != nil {
		err = fmt.Errorf("create conenction error: %s", err.Error())
		return
	}

	_ = client.Do(ctx, "CLIENT", "SETNAME", url.QueryEscape(selConn.Name)).Err()
	// add hook to each node in cluster mode
	if cluster, ok := client.(*redis.ClusterClient); ok {
		err = cluster.ForEachShard(ctx, func(ctx context.Context, cli *redis.Client) error {
			cli.AddHook(hook)
			return nil
		})
		if err != nil {
			err = fmt.Errorf("get cluster nodes error: %s", err.Error())
			return
		}
	} else {
		client.AddHook(hook)
	}

	if _, err = client.Ping(ctx).Result(); err != nil && !errors.Is(err, redis.Nil) {
		err = errors.New("can not connect to redis server:" + err.Error())
		return
	}
	return
}

// get a redis client from local cache or create a new one
// if db >= 0, it will also switch to target database index
func (b *browserService) getRedisClient(server string, db int) (item *connectionItem, err error) {
	var oldItem *connectionItem
	b.mutex.Lock()
	if existing, ok := b.connMap[server]; ok {
		if existing.db == db || db < 0 {
			b.mutex.Unlock()
			return existing, nil
		}
		// close previous connection if database is not the same
		delete(b.connMap, server)
		oldItem = existing
	}
	b.mutex.Unlock()

	if oldItem != nil {
		oldItem.close()
	}

	// recreate new connection after switch database
	selConn := Connection().getConnection(server)
	if selConn == nil {
		return nil, fmt.Errorf("no match connection \"%s\"", server)
	}

	parentCtx := b.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancelFunc := context.WithCancel(parentCtx)
	connConfig := selConn.ConnectionConfig
	connConfig.LastDB = db
	client, err := b.createRedisClient(ctx, connConfig)
	if err != nil {
		cancelFunc()
		return nil, err
	}

	newItem := &connectionItem{
		client:      client,
		ctx:         ctx,
		cancelFunc:  cancelFunc,
		cursor:      map[int]uint64{},
		entryCursor: map[int]entryCursor{},
		stepSize:    int64(selConn.LoadSize),
		db:          db,
	}
	if newItem.stepSize <= 0 {
		newItem.stepSize = consts.DEFAULT_LOAD_SIZE
	}

	var replaced *connectionItem
	b.mutex.Lock()
	if existing, ok := b.connMap[server]; ok {
		if existing.db == db || db < 0 {
			b.mutex.Unlock()
			newItem.close()
			return existing, nil
		}
		replaced = existing
	}
	b.connMap[server] = newItem
	b.mutex.Unlock()

	if replaced != nil {
		replaced.close()
	}
	return newItem, nil
}

// get redis client and try to reset selected database when not exists
func (b *browserService) getRedisClient2(server string, db int) (item *connectionItem, selecetdDB int, err error) {
	selecetdDB = db
	item, err = b.getRedisClient(server, db)
	if err != nil {
		if strings.Contains(err.Error(), "DB index is out of range") && db != 0 {
			if item, err = b.getRedisClient(server, 0); err != nil {
				item = nil
			} else {
				selecetdDB = 0
			}
		}
	}
	return
}

// load current database size
func (b *browserService) loadDBSize(ctx context.Context, client redis.UniversalClient) int64 {
	keyCount, _ := client.DBSize(ctx).Result()
	return keyCount
}

// save current scan cursor
func (b *browserService) setClientCursor(server string, db int, cursor uint64) {
	b.mutex.Lock()
	item, ok := b.connMap[server]
	b.mutex.Unlock()
	if ok {
		item.setCursor(db, cursor)
	}
}

// parse command response content which use "redis info"
// # Keyspace\r\ndb0:keys=2,expires=1,avg_ttl=1877111749\r\ndb1:keys=33,expires=0,avg_ttl=0\r\ndb3:keys=17,expires=0,avg_ttl=0\r\ndb5:keys=3,expires=0,avg_ttl=0\r\n
func (b *browserService) parseInfo(info string) map[string]map[string]string {
	parsedInfo := map[string]map[string]string{}
	lines := strings.Split(info, "\r\n")
	if len(lines) > 0 {
		var subInfo map[string]string
		for _, line := range lines {
			if strings.HasPrefix(line, "#") {
				subInfo = map[string]string{}
				parsedInfo[strings.TrimSpace(strings.TrimLeft(line, "#"))] = subInfo
			} else {
				items := strings.SplitN(line, ":", 2)
				if len(items) < 2 {
					continue
				}
				subInfo[items[0]] = items[1]
			}
		}
	}
	return parsedInfo
}

// parse db item value, content format like below
// keys=2,expires=1,avg_ttl=1877111749
func (b *browserService) parseDBItemInfo(info string) map[string]int {
	ret := map[string]int{}
	items := strings.Split(info, ",")
	for _, item := range items {
		kv := strings.SplitN(item, "=", 2)
		if len(kv) > 1 {
			ret[kv[0]], _ = strconv.Atoi(kv[1])
		}
	}
	return ret
}

// ServerInfo get server info
func (b *browserService) ServerInfo(name string) (resp types.JSResp) {
	item, err := b.getRedisClient(name, -1)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	client, ctx := item.client, item.ctx
	// get database info
	res, err := client.Info(ctx).Result()
	if err != nil {
		resp.Msg = "get server info fail:" + err.Error()
		return
	}

	resp.Success = true
	resp.Data = b.parseInfo(res)
	return
}

// OpenDatabase open select database, and list all keys
// @param path contain connection name and db name
func (b *browserService) OpenDatabase(server string, db int) (resp types.JSResp) {
	b.setClientCursor(server, db, 0)

	item, err := b.getRedisClient(server, db)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	client, ctx := item.client, item.ctx
	maxKeys := b.loadDBSize(ctx, client)

	resp.Success = true
	resp.Data = map[string]any{
		"maxKeys": maxKeys,
	}
	return
}

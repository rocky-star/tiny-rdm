package services

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestSingletonsConcurrentInit(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = Browser()
			_ = Cli()
			_ = Connection()
			_ = Monitor()
			_ = Pubsub()
			_ = Preferences()
			_ = System()
			_ = GA()
		}()
	}
	wg.Wait()
}

func TestBrowserServiceCmdHistoryConcurrencyAndCap(t *testing.T) {
	svc := &browserService{
		connMap:        map[string]*connectionItem{},
		convertCancels: map[string]convertCancelEntry{},
	}

	var wg sync.WaitGroup
	// Concurrent writers
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				svc.appendCmdHistory(cmdHistoryItem{
					Timestamp: int64(i),
					Server:    fmt.Sprintf("srv-%d", id),
					Cmd:       "PING",
				})
			}
		}(w)
	}
	// Concurrent readers & cleaners
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				resp := svc.GetCmdHistory(0, 0)
				if !resp.Success {
					t.Errorf("expected Success=true")
				}
				_ = svc.GetCmdHistory(1, 50)
				_ = svc.GetCmdHistory(999, 50) // out-of-range page must not panic
				if i%25 == 0 {
					svc.CleanCmdHistory()
				}
			}
		}()
	}
	wg.Wait()

	// Verify maxCmdHistorySize cap
	svc.CleanCmdHistory()
	totalToWrite := maxCmdHistorySize + 250
	for i := 0; i < totalToWrite; i++ {
		svc.appendCmdHistory(cmdHistoryItem{Timestamp: int64(i)})
	}
	resp := svc.GetCmdHistory(0, 0)
	data := resp.Data.(map[string]any)
	list := data["list"].([]cmdHistoryItem)
	if len(list) != maxCmdHistorySize {
		t.Fatalf("expected capped history length %d, got %d", maxCmdHistorySize, len(list))
	}
	if list[0].Timestamp != 250 || list[len(list)-1].Timestamp != int64(totalToWrite-1) {
		t.Fatalf("expected newest %d items retained, got [%d .. %d]",
			maxCmdHistorySize, list[0].Timestamp, list[len(list)-1].Timestamp)
	}
}

func TestBrowserServiceConnMapAndCursorConcurrency(t *testing.T) {
	svc := &browserService{
		connMap:        map[string]*connectionItem{},
		convertCancels: map[string]convertCancelEntry{},
	}

	item := &connectionItem{
		cursor:      map[int]uint64{},
		entryCursor: map[int]entryCursor{},
	}
	svc.connMap["s1"] = item

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				svc.setClientCursor("s1", id%4, uint64(i))
				_ = item.getCursor(id % 4)
				_, _, _ = item.getEntryCursor(id%4, "k", "*")
				item.setEntryCursor(id%4, entryCursor{DB: id % 4, Key: "k", Pattern: "*", Cursor: uint64(i)})
			}
		}(g)
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			svc.CloseConnection("s1")
			svc.mutex.Lock()
			svc.connMap["s1"] = &connectionItem{
				cursor:      map[int]uint64{},
				entryCursor: map[int]entryCursor{},
			}
			svc.mutex.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			svc.Stop()
		}
	}()
	wg.Wait()
}

func TestCliServiceSelectedDBConcurrency(t *testing.T) {
	svc := &cliService{
		clients:    map[string]redis.UniversalClient{},
		selectedDB: map[string]int{},
	}
	svc.Start(context.Background())

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			name := fmt.Sprintf("srv-%d", id%3)
			for i := 0; i < 200; i++ {
				svc.setSelectedDB(name, i%16)
				_ = svc.getSelectedDB(name)
			}
		}(g)
	}
	wg.Wait()
	svc.CloseAll()
}

func TestMonitorAndPubsubItemStopIdempotent(t *testing.T) {
	mItem := &monitorItem{closeCh: make(chan struct{})}
	pItem := &pubsubItem{closeCh: make(chan struct{})}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			mItem.stop()
		}()
		go func() {
			defer wg.Done()
			pItem.stop()
		}()
	}
	wg.Wait()
}

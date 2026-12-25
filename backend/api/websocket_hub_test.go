//go:build web

package api

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestWSHubConcurrentEmit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testHub := &WSHub{
		clients: make(map[*wsClient]struct{}),
	}

	r := gin.New()
	r.GET("/ws", testHub.HandleWebSocket)
	srv := httptest.NewServer(r)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("failed to dial ws client 1: %v", err)
	}
	defer conn1.Close()

	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("failed to dial ws client 2: %v", err)
	}
	defer conn2.Close()

	// Wait until both clients are registered
	deadline := time.Now().Add(2 * time.Second)
	for {
		testHub.mutex.RLock()
		count := len(testHub.clients)
		testHub.mutex.RUnlock()
		if count == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for 2 ws clients, got %d", count)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Drain messages from both clients concurrently while emitting
	const senders = 8
	const msgsPerSender = 20
	totalExpected := senders * msgsPerSender

	drain := func(conn *websocket.Conn, done chan error) {
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		for i := 0; i < totalExpected; i++ {
			if _, _, err := conn.ReadMessage(); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}

	done1 := make(chan error, 1)
	done2 := make(chan error, 1)
	go drain(conn1, done1)
	go drain(conn2, done2)

	var wg sync.WaitGroup
	for s := 0; s < senders; s++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for m := 0; m < msgsPerSender; m++ {
				testHub.Emit("test:event", map[string]int{"s": id, "m": m})
			}
		}(s)
	}
	wg.Wait()

	if err := <-done1; err != nil {
		t.Fatalf("client 1 read error: %v", err)
	}
	if err := <-done2; err != nil {
		t.Fatalf("client 2 read error: %v", err)
	}
}

func TestRegisterHandlerConcurrentAccessAndDelete(t *testing.T) {
	testHub := &WSHub{
		clients: make(map[*wsClient]struct{}),
	}

	// Self-unregistering callback must not deadlock
	fired := make(chan struct{}, 1)
	RegisterHandler("ev:self-remove", func(data any) {
		RegisterHandler("ev:self-remove", nil)
		fired <- struct{}{}
	})
	testHub.handleIncoming(WSMessage{Event: "ev:self-remove", Data: "ok"})
	select {
	case <-fired:
	case <-time.After(time.Second):
		t.Fatal("self-removing handler did not execute")
	}

	// Concurrent register, delete, and dispatch
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				RegisterHandler("ev:race", func(data any) {})
				if i%3 == 0 {
					RegisterHandler("ev:race", nil)
				}
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				testHub.handleIncoming(WSMessage{Event: "ev:race", Data: i})
			}
		}()
	}
	wg.Wait()
	RegisterHandler("ev:race", nil)
}

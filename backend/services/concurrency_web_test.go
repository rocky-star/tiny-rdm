//go:build web

package services

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestProcessMonitorPreservesOrderAndExitsOnClose(t *testing.T) {
	var (
		mu       sync.Mutex
		received []string
	)
	prevEmit := EmitEventFunc
	defer func() { EmitEventFunc = prevEmit }()
	EmitEventFunc = func(event string, data any) {
		batch, ok := data.([]string)
		if !ok {
			t.Errorf("expected []string batch, got %T", data)
			return
		}
		mu.Lock()
		received = append(received, batch...)
		mu.Unlock()
	}

	svc := &monitorService{items: map[string]*monitorItem{}}
	ch := make(chan string, 16)
	closeCh := make(chan struct{})
	done := make(chan struct{})

	go func() {
		svc.processMonitor(context.Background(), ch, closeCh, nil, "monitor:test")
		close(done)
	}()

	ch <- "OK"
	const total = 400
	for i := 0; i < total; i++ {
		ch <- fmt.Sprintf("cmd-%d", i)
	}
	close(ch)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("processMonitor did not exit after channel close")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != total {
		t.Fatalf("expected %d messages, got %d", total, len(received))
	}
	for i, msg := range received {
		expected := fmt.Sprintf("cmd-%d", i)
		if msg != expected {
			t.Fatalf("out-of-order message at %d: expected %q, got %q", i, expected, msg)
		}
	}
}

func TestProcessSubscribePreservesOrderAndExitsOnClose(t *testing.T) {
	var (
		mu       sync.Mutex
		received []subMessage
	)
	prevEmit := EmitEventFunc
	defer func() { EmitEventFunc = prevEmit }()
	EmitEventFunc = func(event string, data any) {
		batch, ok := data.([]subMessage)
		if !ok {
			t.Errorf("expected []subMessage batch, got %T", data)
			return
		}
		mu.Lock()
		received = append(received, batch...)
		mu.Unlock()
	}

	svc := &pubsubService{items: map[string]*pubsubItem{}}
	ch := make(chan *redis.Message, 16)
	closeCh := make(chan struct{})
	done := make(chan struct{})

	go func() {
		svc.processSubscribe(context.Background(), ch, closeCh, "sub:test")
		close(done)
	}()

	// nil message should be ignored without panicking
	ch <- nil
	const total = 400
	for i := 0; i < total; i++ {
		ch <- &redis.Message{
			Channel: "ch",
			Payload: fmt.Sprintf("msg-%d", i),
		}
	}
	close(ch)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("processSubscribe did not exit after channel close")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != total {
		t.Fatalf("expected %d messages, got %d", total, len(received))
	}
	for i, msg := range received {
		expected := fmt.Sprintf("msg-%d", i)
		if msg.Message != expected {
			t.Fatalf("out-of-order message at %d: expected %q, got %q", i, expected, msg.Message)
		}
	}
}

func TestEventsOnceAndOffCleanup(t *testing.T) {
	var (
		mu       sync.Mutex
		handlers = map[string]func(any){}
	)
	prevReg := RegisterHandlerFunc
	defer func() { RegisterHandlerFunc = prevReg }()
	RegisterHandlerFunc = func(event string, handler func(any)) {
		mu.Lock()
		defer mu.Unlock()
		if handler == nil {
			delete(handlers, event)
		} else {
			handlers[event] = handler
		}
	}

	calls := 0
	EventsOnce(context.Background(), "ev:once", func(data ...any) {
		calls++
	})

	mu.Lock()
	h := handlers["ev:once"]
	mu.Unlock()
	if h == nil {
		t.Fatal("expected handler registered")
	}
	h("first")
	h("second")
	if calls != 1 {
		t.Fatalf("expected callback invoked once, got %d", calls)
	}
	mu.Lock()
	_, stillExists := handlers["ev:once"]
	mu.Unlock()
	if stillExists {
		t.Fatal("expected EventsOnce to remove handler after firing")
	}

	EventsOn(context.Background(), "ev:on", func(data ...any) {})
	EventsOff(context.Background(), "ev:on")
	mu.Lock()
	_, stillExists = handlers["ev:on"]
	mu.Unlock()
	if stillExists {
		t.Fatal("expected EventsOff to remove handler")
	}
}

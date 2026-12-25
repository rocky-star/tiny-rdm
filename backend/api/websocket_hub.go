//go:build web

package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	// wsMaxMessageSize limits incoming WebSocket messages to 1MB
	wsMaxMessageSize = 1 << 20
	// wsWriteWait is the time allowed to write a message
	wsWriteWait = 10 * time.Second
	// wsMaxClients limits concurrent WebSocket connections
	wsMaxClients = 50
)

// WSMessage represents a WebSocket message
type WSMessage struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

type wsClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

// WSHub manages all WebSocket connections
type WSHub struct {
	clients map[*wsClient]struct{}
	mutex   sync.RWMutex
}

var hub *WSHub
var onceHub sync.Once

func Hub() *WSHub {
	onceHub.Do(func() {
		hub = &WSHub{
			clients: make(map[*wsClient]struct{}),
		}
	})
	return hub
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		// Origin validation is handled by wsAuthCheck middleware
		// Allow all here to avoid double-checking
		return true
	},
}

// Emit sends an event to all connected WebSocket clients
func (h *WSHub) Emit(event string, data any) {
	msg := WSMessage{Event: event, Data: data}
	jsonData, err := json.Marshal(msg)
	if err != nil {
		return
	}

	h.mutex.RLock()
	clients := make([]*wsClient, 0, len(h.clients))
	for client := range h.clients {
		clients = append(clients, client)
	}
	h.mutex.RUnlock()

	for _, client := range clients {
		client.writeMu.Lock()
		client.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
		if err := client.conn.WriteMessage(websocket.TextMessage, jsonData); err != nil {
			log.Printf("ws write error: %v", err)
		}
		client.writeMu.Unlock()
	}
}

// HandleWebSocket handles WebSocket upgrade and connection lifecycle
func (h *WSHub) HandleWebSocket(c *gin.Context) {
	// Fast check max clients before upgrading
	h.mutex.RLock()
	clientCount := len(h.clients)
	h.mutex.RUnlock()
	if clientCount >= wsMaxClients {
		c.JSON(http.StatusServiceUnavailable, gin.H{"msg": "too many connections"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ws upgrade error: %v", err)
		return
	}

	// Set read limits to prevent oversized messages
	conn.SetReadLimit(wsMaxMessageSize)

	client := &wsClient{conn: conn}
	h.mutex.Lock()
	if len(h.clients) >= wsMaxClients {
		h.mutex.Unlock()
		conn.Close()
		return
	}
	h.clients[client] = struct{}{}
	h.mutex.Unlock()

	defer func() {
		h.mutex.Lock()
		delete(h.clients, client)
		h.mutex.Unlock()
		conn.Close()
	}()

	// read loop - handle incoming messages (e.g. CLI input)
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var msg WSMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}
		h.handleIncoming(msg)
	}
}

// handleIncoming processes messages from the client
func (h *WSHub) handleIncoming(msg WSMessage) {
	// dispatch CLI input events etc.
	handlersMu.RLock()
	handler, ok := incomingHandlers[msg.Event]
	handlersMu.RUnlock()
	if ok && handler != nil {
		handler(msg.Data)
	}
}

var (
	handlersMu       sync.RWMutex
	incomingHandlers = map[string]func(data any){}
)

// RegisterHandler registers or removes (when handler is nil) a handler for incoming WebSocket events
func RegisterHandler(event string, handler func(data any)) {
	handlersMu.Lock()
	if handler == nil {
		delete(incomingHandlers, event)
	} else {
		incomingHandlers[event] = handler
	}
	handlersMu.Unlock()
}

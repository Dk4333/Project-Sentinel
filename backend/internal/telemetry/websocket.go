package telemetry

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for dev
	},
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// Hub manages WebSocket client connections and broadcasts metrics snapshots.
type Hub struct {
	mu      sync.Mutex
	clients map[*websocket.Conn]bool

	collector *Collector
}

// NewHub creates a new WebSocket hub connected to the given collector.
func NewHub(collector *Collector) *Hub {
	return &Hub{
		clients:   make(map[*websocket.Conn]bool),
		collector: collector,
	}
}

// HandleWS is the HTTP handler that upgrades connections to WebSocket.
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[WS] Upgrade error: %v", err)
		return
	}

	h.mu.Lock()
	h.clients[conn] = true
	h.mu.Unlock()

	log.Printf("[WS] Client connected (%d total)", h.clientCount())

	// Read loop: just handle ping/pong and detect disconnects
	defer func() {
		h.mu.Lock()
		delete(h.clients, conn)
		h.mu.Unlock()
		conn.Close()
		log.Printf("[WS] Client disconnected (%d total)", h.clientCount())
	}()

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}
}

// StartBroadcast begins sending metrics snapshots to all connected clients
// at the specified interval. This should be run in a goroutine.
func (h *Hub) StartBroadcast(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		snapshot := h.collector.Snapshot()
		data, err := json.Marshal(snapshot)
		if err != nil {
			log.Printf("[WS] Marshal error: %v", err)
			continue
		}

		h.mu.Lock()
		for conn := range h.clients {
			conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				// Client is slow or disconnected — remove it
				conn.Close()
				delete(h.clients, conn)
			}
		}
		h.mu.Unlock()
	}
}

// clientCount returns the current number of connected clients.
func (h *Hub) clientCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

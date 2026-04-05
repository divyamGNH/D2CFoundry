package websocket

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer.
	pongWait = 60 * time.Second

	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = 54 * time.Second
)

// ClientKey is "roomId:clientId"
func ClientKey(roomID, clientID string) string {
	return roomID + ":" + clientID
}

// Client represents a WebSocket client in a room
type Client struct {
	Conn     *websocket.Conn
	RoomID   string
	ClientID string
	Send     chan []byte
	Hub      *Hub
	once     sync.Once // ensures cleanup runs exactly once
}

// cleanup unregisters the client and closes the connection exactly once.
// Both the read pump and write pump defer this, but sync.Once guarantees
// it only executes a single time — preventing a double-close panic on the
// Send channel.
func (c *Client) cleanup() {
	c.once.Do(func() {
		c.Hub.Unregister(c.RoomID, c.ClientID)
		c.Conn.Close()
	})
}

// Hub maintains the set of active clients and broadcasts messages to the correct client
type Hub struct {
	// Registered clients: key = roomId:clientId
	clients map[string]*Client
	mu      sync.RWMutex
}

// NewHub creates a new Hub
func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*Client),
	}
}

// Register adds a client to the hub
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := ClientKey(client.RoomID, client.ClientID)
	if old, ok := h.clients[key]; ok {
		old.Conn.Close()
	}
	h.clients[key] = client
	log.Printf("WebSocket client registered: %s (room: %s)", client.ClientID, client.RoomID)
}

// Unregister removes a client from the hub
func (h *Hub) Unregister(roomID, clientID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := ClientKey(roomID, clientID)
	if client, ok := h.clients[key]; ok {
		close(client.Send)
		delete(h.clients, key)
		log.Printf("WebSocket client unregistered: %s (room: %s)", clientID, roomID)
	}
}

// SendToClient sends a message to a specific client in a room
func (h *Hub) SendToClient(roomID, toClientID string, message []byte) bool {
	h.mu.RLock()
	key := ClientKey(roomID, toClientID)
	client, ok := h.clients[key]
	h.mu.RUnlock()

	if !ok || client == nil {
		return false
	}

	select {
	case client.Send <- message:
		return true
	default:
		log.Printf("WebSocket send buffer full for client %s", toClientID)
		return false
	}
}

// IsClientConnected returns true if the client is connected via WebSocket
func (h *Hub) IsClientConnected(roomID, clientID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[ClientKey(roomID, clientID)]
	return ok
}

// Run starts the client's write pump with periodic ping heartbeats.
func (c *Client) Run() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.cleanup()
	}()

	for {
		select {
		case message, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Hub closed the channel — send a close frame and exit.
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("WebSocket write error: %v", err)
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// WSMessage represents a message sent over WebSocket
type WSMessage struct {
	Type    string      `json:"type"`    // "sdp", "ice", "signal", "join"
	From    string      `json:"from"`    // sender clientId
	To      string      `json:"to"`      // target clientId (optional for broadcast)
	Payload interface{} `json:"payload"` // type-specific payload
}

// ParseWSMessage parses incoming WebSocket message
func ParseWSMessage(data []byte) (*WSMessage, error) {
	var msg WSMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// SerializeWSMessage serializes a message for sending
func SerializeWSMessage(msg *WSMessage) ([]byte, error) {
	return json.Marshal(msg)
}

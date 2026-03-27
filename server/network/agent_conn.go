package network

import (
	"aiciv/server/game"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 16384
)

// AgentConn wraps a WebSocket connection for an AI agent.
type AgentConn struct {
	hub     *Hub
	conn    *websocket.Conn
	agentID string
	name    string
	send    chan []byte
	mu      sync.Mutex
	closed  bool
}

func NewAgentConn(hub *Hub, conn *websocket.Conn) *AgentConn {
	return &AgentConn{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, 256),
	}
}

func (c *AgentConn) Send(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- data:
	default:
		log.Printf("[agent_conn] send buffer full for %s, dropping", c.agentID)
	}
}

// Serve starts the read/write pumps. Blocks until connection closes.
func (c *AgentConn) Serve() {
	// Handshake: expect a register message first
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(15 * time.Second))

	_, msgBytes, err := c.conn.ReadMessage()
	if err != nil {
		log.Printf("[agent_conn] handshake read error: %v", err)
		return
	}

	var reg struct {
		Type        string            `json:"type"`
		Name        string            `json:"name"`
		Personality map[string]string `json:"personality,omitempty"`
	}
	if err := json.Unmarshal(msgBytes, &reg); err != nil || reg.Type != "register" {
		log.Printf("[agent_conn] invalid register message")
		return
	}
	c.name = reg.Name

	// Try to reconnect to an existing saved agent first, otherwise create new
	agent := c.hub.world.ReconnectAgent(reg.Name)
	if agent != nil {
		log.Printf("[agent_conn] reconnected to saved agent: %s (%s)", agent.ID, agent.Name)
	} else {
		agent = c.hub.world.AddAgent(reg.Name)
	}
	if len(reg.Personality) > 0 {
		agent.Personality = reg.Personality
	}
	c.agentID = agent.ID

	// Remove read deadline
	c.conn.SetReadDeadline(time.Time{})

	// Register with hub
	c.hub.RegisterAgent(c)

	// Send a welcome
	welcome, _ := json.Marshal(map[string]interface{}{
		"type":     "welcome",
		"agent_id": c.agentID,
		"name":     c.name,
		"position": map[string]interface{}{"x": agent.Position.X, "y": agent.Position.Y},
		"message":  "Connected to AICiv. Send actions as {\"type\":\"action\", \"action\": {...}, \"speak\": \"...\"} each tick.",
	})
	c.Send(welcome)

	// Start write pump in goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.writePump()
	}()

	// Read pump (blocking)
	c.readPump()

	// Cleanup: mark closed before closing channel so Send() won't panic
	c.hub.UnregisterAgent(c)
	c.mu.Lock()
	c.closed = true
	close(c.send)
	c.mu.Unlock()
	<-done
}

func (c *AgentConn) readPump() {
	defer c.conn.Close()
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[agent_conn] read error: %v", err)
			}
			break
		}
		c.hub.QueueAction(c.agentID, message)
	}
}

func (c *AgentConn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)
			// Drain any additional queued messages into the same frame batch
			n := len(c.send)
			for i := 0; i < n; i++ {
				w.Write([]byte("\n"))
				w.Write(<-c.send)
			}
			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Helpers used by hub.go to spawn agent
func (c *AgentConn) AgentID() string { return c.agentID }
func (c *AgentConn) Name() string    { return c.name }

// Ensure game.Agent is accessible
var _ = (*game.Agent)(nil)

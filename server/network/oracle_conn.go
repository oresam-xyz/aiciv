package network

import (
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// OracleConn is a bidirectional WebSocket connection for the Oracle.
// Unlike ViewerConn, the oracle can also send commands back to the server.
type OracleConn struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	mu     sync.Mutex
	closed bool
}

func NewOracleConn(hub *Hub, conn *websocket.Conn) *OracleConn {
	return &OracleConn{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, 512),
	}
}

func (oc *OracleConn) Send(data []byte) {
	oc.mu.Lock()
	defer oc.mu.Unlock()
	if oc.closed {
		return
	}
	select {
	case oc.send <- data:
	default:
		log.Printf("[oracle_conn] send buffer full, dropping frame")
	}
}

// Serve registers with the hub, then runs concurrent read/write pumps.
// Blocks until the connection closes.
func (oc *OracleConn) Serve() {
	oc.hub.AddOracle(oc)
	done := make(chan struct{})
	go func() {
		defer close(done)
		oc.writePump()
	}()
	// Read oracle→server messages (commentary + god commands).
	// 64MB limit: commentary may include base64-encoded WAV audio.
	oc.conn.SetReadLimit(64 * 1024 * 1024)
	oc.conn.SetReadDeadline(time.Now().Add(pongWait))
	oc.conn.SetPongHandler(func(string) error {
		oc.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, msgBytes, err := oc.conn.ReadMessage()
		if err != nil {
			break
		}
		oc.hub.QueueOracleMessage(msgBytes)
	}
	oc.hub.RemoveOracle(oc)
	oc.mu.Lock()
	if !oc.closed {
		oc.closed = true
		close(oc.send)
	}
	oc.mu.Unlock()
	<-done
}

func (oc *OracleConn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		oc.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-oc.send:
			oc.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				oc.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := oc.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			oc.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := oc.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

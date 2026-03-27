package network

import (
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ViewerConn is a read-only WebSocket connection for spectators.
type ViewerConn struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	mu     sync.Mutex
	closed bool
}

func NewViewerConn(hub *Hub, conn *websocket.Conn) *ViewerConn {
	return &ViewerConn{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, 512),
	}
}

func (vc *ViewerConn) Send(data []byte) {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	if vc.closed {
		return
	}
	select {
	case vc.send <- data:
	default:
		log.Printf("[viewer_conn] send buffer full, dropping frame")
	}
}

func (vc *ViewerConn) Serve() {
	vc.hub.RegisterViewer(vc)
	done := make(chan struct{})
	go func() {
		defer close(done)
		vc.writePump()
	}()
	// Read incoming viewer commands
	vc.conn.SetReadLimit(4096)
	vc.conn.SetReadDeadline(time.Now().Add(pongWait))
	vc.conn.SetPongHandler(func(string) error {
		vc.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, msgBytes, err := vc.conn.ReadMessage()
		if err != nil {
			break
		}
		vc.hub.QueueViewerCommand(msgBytes)
	}
	vc.hub.UnregisterViewer(vc)
	vc.mu.Lock()
	vc.closed = true
	close(vc.send)
	vc.mu.Unlock()
	<-done
}

func (vc *ViewerConn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		vc.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-vc.send:
			vc.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				vc.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := vc.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			vc.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := vc.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

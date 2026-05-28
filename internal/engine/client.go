package engine

import (
	"log/slog"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yudjinn/heimdall/internal/model"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10 // 54 seconds
	maxMessageSize = 512
	sendBufferSize = 64
)

type Client struct {
	hub        *Hub
	conn       *websocket.Conn
	Send       chan model.DashboardMessage
	FactoryID  string
	RemoteAddr string
}

func NewClient(hub *Hub, conn *websocket.Conn, factoryID string) *Client {
	return &Client{
		hub:        hub,
		conn:       conn,
		Send:       make(chan model.DashboardMessage, sendBufferSize),
		FactoryID:  factoryID,
		RemoteAddr: conn.RemoteAddr().String(),
	}
}

func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister <- c
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Warn("unexpected close", "remote", c.RemoteAddr)
			}
			return
		}
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.Send:
			if !ok {
				// Hub closed channel - write a close frame and exit
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteJSON(msg); err != nil {
				slog.Warn("write error", "remote", c.RemoteAddr, "error", err)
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

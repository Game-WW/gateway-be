package socket

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
)

const closeAuthExpired = 4401

var errAccessTokenExpired = errors.New("access token expired")

type connection struct {
	ws        *websocket.Conn
	ctx       context.Context
	cancel    context.CancelFunc
	workers   sync.WaitGroup
	writeMu   sync.Mutex
	closeOnce sync.Once
}

func newConnection(ctx context.Context, ws *websocket.Conn) *connection {
	ctx, cancel := context.WithCancel(ctx)
	conn := &connection{ws: ws, ctx: ctx, cancel: cancel}
	ws.SetReadLimit(4096)
	ws.SetReadDeadline(time.Now().Add(70 * time.Second))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(70 * time.Second))
	})
	conn.run(conn.ping)
	return conn
}

func (c *connection) run(work func()) {
	c.workers.Add(1)
	go func() {
		defer c.workers.Done()
		work()
	}()
}

func (c *connection) close() {
	c.shutdown()
	c.workers.Wait()
}

func (c *connection) shutdown() {
	c.closeOnce.Do(func() {
		if errors.Is(context.Cause(c.ctx), errAccessTokenExpired) {
			message := websocket.FormatCloseMessage(closeAuthExpired, "access token expired")
			c.ws.WriteControl(websocket.CloseMessage, message, time.Now().Add(time.Second))
		}
		c.cancel()
		c.ws.Close()
	})
}

func (c *connection) read() (command, error) {
	var cmd command
	if err := c.ws.ReadJSON(&cmd); err != nil {
		return command{}, err
	}
	return cmd, c.ctx.Err()
}

func (c *connection) send(e event) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if err := c.ctx.Err(); err != nil {
		return err
	}
	c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	err := c.ws.WriteJSON(e)
	if err != nil {
		c.shutdown()
	}
	return err
}

func (c *connection) ping() {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.ctx.Done():
			c.shutdown()
			return
		case <-ticker.C:
			if c.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				c.shutdown()
				return
			}
		}
	}
}

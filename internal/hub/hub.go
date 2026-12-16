package hub

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	json "encoding/json/v2"
)

const (
	sendBufferSize = 256
	writeTimeout   = 10 * time.Second
)

type Client struct {
	send chan []byte
}

type Hub struct {
	mu           sync.Mutex
	clients      map[*Client]struct{}
	snapshotFunc func() any
}

func New(snapshotFunc func() any) *Hub {
	return &Hub{
		clients:      make(map[*Client]struct{}),
		snapshotFunc: snapshotFunc,
	}
}

func (h *Hub) Broadcast(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Error("marshal broadcast event", "error", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		select {
		case client.send <- data:
		default:
			// Slow client: drop it so it can reconnect and resync via snapshot.
			close(client.send)
			delete(h.clients, client)
		}
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		slog.Debug("websocket accept failed", "error", err)
		return
	}
	defer conn.CloseNow()

	client := &Client{send: make(chan []byte, sendBufferSize)}
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if _, ok := h.clients[client]; ok {
			delete(h.clients, client)
			close(client.send)
		}
		h.mu.Unlock()
	}()

	if snap := h.snapshotFunc(); snap != nil {
		if data, err := json.Marshal(snap); err == nil {
			select {
			case client.send <- data:
			default:
			}
		}
	}

	ctx := conn.CloseRead(r.Context())
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-client.send:
			if !ok {
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(writeCtx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

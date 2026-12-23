package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type wsClient struct {
	conn *websocket.Conn
	mu   sync.RWMutex
	subs map[string]bool // e.g. "room:<id>"
}

type wsClientCmd struct {
	Sub   string `json:"sub"`
	Unsub string `json:"unsub"`
}

type WSHub struct {
	auth           *AuthManager
	allowedOrigins map[string]bool

	mu      sync.RWMutex
	clients map[*wsClient]struct{}
}

func NewWSHub(auth *AuthManager, allowedOrigins []string) *WSHub {
	origins := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		o = strings.TrimSpace(o)
		if o != "" {
			origins[o] = true
		}
	}
	return &WSHub{
		auth:           auth,
		allowedOrigins: origins,
		clients:        make(map[*wsClient]struct{}),
	}
}

func (h *WSHub) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if len(h.allowedOrigins) == 0 || h.allowedOrigins["*"] {
		return true
	}
	if h.allowedOrigins[origin] {
		return true
	}
	// Allow same-host origin
	return strings.HasSuffix(origin, "://"+r.Host)
}

func (h *WSHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Require single-use WS ticket OR valid session cookie
	ticket := r.URL.Query().Get("ticket")
	var ok bool
	if ticket != "" {
		_, ok = h.auth.ConsumeWSTicket(ticket)
	} else if tok := extractBearerOrCookie(r); tok != "" {
		_, err := h.auth.ParseToken(tok)
		ok = err == nil
	}
	if !ok && h.auth.DemoClaims() != nil {
		ok = true
	}
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "valid ws ticket required"})
		return
	}

	upgrader := websocket.Upgrader{CheckOrigin: h.checkOrigin}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &wsClient{conn: conn, subs: make(map[string]bool)}
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.clients, client)
		h.mu.Unlock()
		_ = conn.Close()
	}()

	conn.SetReadLimit(4096)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var cmd wsClientCmd
		if json.Unmarshal(data, &cmd) == nil {
			client.mu.Lock()
			if cmd.Sub != "" {
				client.subs[cmd.Sub] = true
			}
			if cmd.Unsub != "" {
				delete(client.subs, cmd.Unsub)
			}
			client.mu.Unlock()
		}
	}
}

// BroadcastScoped sends message to all clients (if scope=="") or only clients subscribed to scope (e.g. "room:<id>").
func (h *WSHub) BroadcastScoped(scope string, raw []byte) {
	h.mu.RLock()
	targets := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		if scope == "" {
			targets = append(targets, c)
			continue
		}
		c.mu.RLock()
		sub := c.subs[scope]
		c.mu.RUnlock()
		if sub {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range targets {
		_ = c.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if err := c.conn.WriteMessage(websocket.TextMessage, raw); err != nil {
			log.Printf("[ws] drop client: %v", err)
			h.mu.Lock()
			delete(h.clients, c)
			h.mu.Unlock()
			_ = c.conn.Close()
		}
	}
}

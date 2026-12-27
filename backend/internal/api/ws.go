package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	wsWriteWait   = 5 * time.Second
	wsPongWait    = 60 * time.Second
	wsPingPeriod  = 45 * time.Second
	wsSendBufSize = 64
)

type wsClient struct {
	conn   *websocket.Conn
	claims *Claims
	send   chan []byte

	mu        sync.RWMutex
	subs      map[string]bool // e.g. "room:<id>"
	closeOnce sync.Once
	closed    bool
}

func (c *wsClient) closeSend() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		close(c.send)
		c.mu.Unlock()
	})
}

func (c *wsClient) enqueue(raw []byte) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- raw:
		return true
	default:
		return false
	}
}

func (c *wsClient) writePump() {
	ticker := time.NewTicker(wsPingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				slog.Warn("ws write failed, dropping client", "component", "ws", "error", err)
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

type wsClientCmd struct {
	Sub   string `json:"sub"`
	Unsub string `json:"unsub"`
}

type WSHub struct {
	auth           *AuthManager
	allowedOrigins map[string]bool
	roomAuthorizer func(ctx context.Context, c *Claims, roomID string) bool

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

// ClientCount returns the number of currently connected WebSocket sessions.
func (h *WSHub) ClientCount() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	n := len(h.clients)
	h.mu.RUnlock()
	return n
}

// SetRoomAuthorizer injects RBAC room scope checks for WebSocket room subscriptions and scoped broadcasts.
func (h *WSHub) SetRoomAuthorizer(fn func(ctx context.Context, c *Claims, roomID string) bool) {
	h.mu.Lock()
	h.roomAuthorizer = fn
	h.mu.Unlock()
}

func isSameHostOrigin(origin, reqHost string) bool {
	if origin == "" || reqHost == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, reqHost)
}

func (h *WSHub) checkOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if h.allowedOrigins["*"] || h.allowedOrigins[origin] {
		return true
	}
	return isSameHostOrigin(origin, r.Host)
}

func (h *WSHub) canClientAccessRoom(ctx context.Context, c *Claims, roomID string) bool {
	if c == nil {
		return false
	}
	h.mu.RLock()
	authFn := h.roomAuthorizer
	h.mu.RUnlock()
	if authFn != nil {
		return authFn(ctx, c, roomID)
	}
	allowed, restricted := c.AllowedRoomSet()
	if !restricted && !c.IsVendorScoped() {
		return true
	}
	if c.IsVendorScoped() {
		return false
	}
	return roomID != "" && allowed[roomID]
}

func isRestrictedClaims(c *Claims) bool {
	if c == nil {
		return true
	}
	return c.Role == "site_owner" || c.IsVendorScoped()
}

func (h *WSHub) removeClient(client *wsClient) {
	h.mu.Lock()
	delete(h.clients, client)
	h.mu.Unlock()
	client.closeSend()
}

func (h *WSHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Require single-use WS ticket OR valid session cookie/bearer/API key.
	// If an explicit credential was supplied and fails validation, never fall back to demo mode.
	ticket := r.URL.Query().Get("ticket")
	tok := extractBearerOrCookie(r)
	var claims *Claims
	var ok bool
	if ticket != "" {
		claims, ok = h.auth.ConsumeWSTicket(ticket)
	} else if tok != "" {
		if parsed, err := h.auth.AuthenticateToken(r.Context(), tok); err == nil {
			claims = parsed
			ok = true
		}
	} else if demo := h.auth.DemoClaims(); demo != nil {
		claims = demo
		ok = true
	}
	if !ok || claims == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "valid ws ticket required"})
		return
	}

	upgrader := websocket.Upgrader{CheckOrigin: h.checkOrigin}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := &wsClient{
		conn:   conn,
		claims: claims,
		send:   make(chan []byte, wsSendBufSize),
		subs:   make(map[string]bool),
	}
	h.mu.Lock()
	h.clients[client] = struct{}{}
	h.mu.Unlock()

	go client.writePump()

	defer func() {
		h.removeClient(client)
		_ = conn.Close()
	}()

	conn.SetReadLimit(4096)
	_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(wsPongWait))
	})

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var cmd wsClientCmd
		if json.Unmarshal(data, &cmd) == nil {
			if cmd.Sub != "" {
				if strings.HasPrefix(cmd.Sub, "room:") {
					roomID := strings.TrimPrefix(cmd.Sub, "room:")
					if !h.canClientAccessRoom(r.Context(), client.claims, roomID) {
						continue
					}
				} else if isRestrictedClaims(client.claims) {
					continue
				}
				client.mu.Lock()
				client.subs[cmd.Sub] = true
				client.mu.Unlock()
			}
			if cmd.Unsub != "" {
				client.mu.Lock()
				delete(client.subs, cmd.Unsub)
				client.mu.Unlock()
			}
		}
	}
}

// BroadcastScoped sends message to all authorized clients (if scope=="") or only clients subscribed to scope (e.g. "room:<id>").
// Safe for concurrent callers; slow clients are disconnected rather than blocking other subscribers.
func (h *WSHub) BroadcastScoped(scope string, raw []byte) {
	roomScope := ""
	if strings.HasPrefix(scope, "room:") {
		roomScope = strings.TrimPrefix(scope, "room:")
	}
	h.broadcastInternal(scope, roomScope, raw)
}

// BroadcastEvent sends an event frame to all unrestricted clients, and only to restricted (site_owner/vendor)
// clients whose scope explicitly permits roomID.
func (h *WSHub) BroadcastEvent(roomID string, raw []byte) {
	h.broadcastInternal("", roomID, raw)
}

func (h *WSHub) broadcastInternal(subScope, roomID string, raw []byte) {
	h.mu.RLock()
	clients := make([]*wsClient, 0, len(h.clients))
	for client := range h.clients {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	for _, c := range clients {
		if subScope != "" {
			c.mu.RLock()
			sub := c.subs[subScope]
			c.mu.RUnlock()
			if !sub {
				continue
			}
		}
		if isRestrictedClaims(c.claims) {
			if roomID == "" || !h.canClientAccessRoom(context.Background(), c.claims, roomID) {
				continue
			}
		}

		if !c.enqueue(raw) {
			slog.Warn("ws slow client buffer full, dropping client", "component", "ws")
			h.removeClient(c)
		}
	}
}

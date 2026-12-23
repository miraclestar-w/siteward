package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestResolveCORSOriginPreventsCredentialReflection(t *testing.T) {
	// Wildcard "*" MUST NOT set Allow-Credentials: true
	orig, creds := resolveCORSOrigin("https://evil.example.com", "dcim.corp.local", map[string]bool{"*": true})
	if orig != "*" || creds {
		t.Fatalf("wildcard must return (*, false), got (%q, %v)", orig, creds)
	}

	// Empty allowlist must NOT reflect arbitrary cross-origin
	orig, creds = resolveCORSOrigin("https://evil.example.com", "dcim.corp.local", map[string]bool{})
	if orig != "" || creds {
		t.Fatalf("empty allowlist must reject cross-origin, got (%q, %v)", orig, creds)
	}

	// Forged suffix spoofing host MUST be rejected
	orig, creds = resolveCORSOrigin("https://evil.com/://dcim.corp.local", "dcim.corp.local", map[string]bool{})
	if orig != "" || creds {
		t.Fatalf("spoofed suffix origin must be rejected, got (%q, %v)", orig, creds)
	}

	// Same-host origin is allowed with credentials
	orig, creds = resolveCORSOrigin("https://dcim.corp.local", "dcim.corp.local", map[string]bool{})
	if orig != "https://dcim.corp.local" || !creds {
		t.Fatalf("same-host origin expected (origin, true), got (%q, %v)", orig, creds)
	}

	// Explicit allowlist origin is allowed with credentials
	orig, creds = resolveCORSOrigin("http://localhost:5173", "127.0.0.1:8081", map[string]bool{"http://localhost:5173": true})
	if orig != "http://localhost:5173" || !creds {
		t.Fatalf("explicitly allowed origin expected (origin, true), got (%q, %v)", orig, creds)
	}
}

func TestWSHubConcurrentBroadcastAndScopeIsolation(t *testing.T) {
	auth := NewAuthManager("ws-test-secret-0123456789abcdef", "peer-secret-012345")
	hub := NewWSHub(auth, []string{"http://localhost:5173"})
	hub.SetRoomAuthorizer(func(_ context.Context, c *Claims, roomID string) bool {
		allowed, restricted := c.AllowedRoomSet()
		if !restricted {
			return true
		}
		return allowed[roomID]
	})

	ts := httptest.NewServer(hub)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")

	dialWithClaims := func(c *Claims) *websocket.Conn {
		t.Helper()
		ticket, err := auth.IssueWSTicket(c)
		if err != nil {
			t.Fatalf("issue ticket: %v", err)
		}
		conn, _, err := websocket.DefaultDialer.Dial(wsBase+"?ticket="+ticket, nil)
		if err != nil {
			t.Fatalf("ws dial failed: %v", err)
		}
		return conn
	}

	adminConn := dialWithClaims(&Claims{UserID: "u-admin", Username: "admin", Role: "admin"})
	defer adminConn.Close()
	ownerConn := dialWithClaims(&Claims{UserID: "u-owner", Username: "owner-a", Role: "site_owner", SiteScopes: []string{"room-a"}})
	defer ownerConn.Close()

	// site_owner subscribes to both allowed room-a and unauthorized room-b
	_ = ownerConn.WriteJSON(map[string]string{"sub": "room:room-a"})
	_ = ownerConn.WriteJSON(map[string]string{"sub": "room:room-b"})
	_ = adminConn.WriteJSON(map[string]string{"sub": "room:room-b"})
	time.Sleep(80 * time.Millisecond)

	// Concurrently hammer BroadcastScoped & BroadcastEvent across goroutines (verifies -race safety)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			msgA, _ := json.Marshal(map[string]any{"room": "room-a", "i": idx})
			msgB, _ := json.Marshal(map[string]any{"room": "room-b", "i": idx})
			msgGlobal, _ := json.Marshal(map[string]any{"room": "global", "i": idx})
			hub.BroadcastScoped("room:room-a", msgA)
			hub.BroadcastScoped("room:room-b", msgB)
			hub.BroadcastEvent("room-b", msgB)
			hub.BroadcastEvent("", msgGlobal)
		}(i)
	}
	wg.Wait()

	// Collect all messages received by ownerConn; must ONLY contain room-a
	_ = ownerConn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	gotA := 0
	for {
		_, data, err := ownerConn.ReadMessage()
		if err != nil {
			break
		}
		var m map[string]any
		if json.Unmarshal(data, &m) == nil {
			if m["room"] != "room-a" {
				t.Fatalf("site_owner received unauthorized ws payload: %s", string(data))
			}
			gotA++
		}
	}
	if gotA != 8 {
		t.Fatalf("site_owner expected 8 messages from room-a, got %d", gotA)
	}
}

func TestPeerSecretRejectsEmptySecretAndProxyClientIP(t *testing.T) {
	emptyPeerAuth := NewAuthManager("jwt-secret-123456", "")
	handler := emptyPeerAuth.RequirePeerSecret(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/internal/peer-health", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty peer secret must deny requests with 401, got %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "172.18.0.5:54321"
	req.Header.Set("X-Real-IP", "203.0.113.42")
	if got := ClientIPForRequest(req); got != "203.0.113.42" {
		t.Fatalf("expected proxied client IP 203.0.113.42, got %q", got)
	}

	// Untrusted public peer cannot spoof X-Real-IP unless TRUST_PROXY=true
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req2.RemoteAddr = "198.51.100.7:12345"
	req2.Header.Set("X-Real-IP", "1.2.3.4")
	if got := ClientIPForRequest(req2); got != "198.51.100.7" {
		t.Fatalf("untrusted public peer must not spoof IP, got %q", got)
	}
}

func TestTightenedRBACRoutesForLocationsAndAuditLogs(t *testing.T) {
	auth := NewAuthManager("test-jwt-secret-0123456789abcdef", "peer-secret-012345")
	srv := &Server{
		auth: auth,
		mux:  http.NewServeMux(),
	}
	srv.routes()

	ownerTok, _ := auth.SignToken("u-so", "so", "SiteOwner", "site_owner", "", []string{"room-1"})
	opTok, _ := auth.SignToken("u-op", "op", "Operator", "operator", "", nil)

	for _, tc := range []struct {
		method string
		path   string
		token  string
	}{
		{http.MethodPost, "/api/v1/locations", ownerTok},
		{http.MethodPost, "/api/v1/locations", opTok},
		{http.MethodGet, "/api/v1/system/audit-logs", ownerTok},
		{http.MethodGet, "/api/v1/system/audit-logs", opTok},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		srv.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s expected 403 Forbidden, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dcim/internal/store"
)

func TestAPITokenGenerationAndAuthMiddleware(t *testing.T) {
	plain, prefix, hash, err := store.GenerateAPITokenSecret()
	if err != nil {
		t.Fatalf("GenerateAPITokenSecret failed: %v", err)
	}
	if !strings.HasPrefix(plain, store.APITokenPrefix) {
		t.Fatalf("expected prefix %s, got %q", store.APITokenPrefix, plain)
	}
	if !strings.HasPrefix(plain, prefix) {
		t.Fatalf("expected plain token to start with display prefix %q", prefix)
	}
	if hash != store.HashAPIToken(plain) || len(hash) != 64 {
		t.Fatalf("unexpected sha256 hash: %q", hash)
	}

	auth := NewAuthManager("test-jwt-secret", "peer-secret")
	auth.SetAPITokenResolver(func(ctx context.Context, rawToken string) (*Claims, error) {
		if store.HashAPIToken(rawToken) == hash {
			return &Claims{
				UserID:     "api_token:1",
				Username:   "token:cmdb-sync",
				Role:       "viewer",
				SiteScopes: []string{"room-1"},
			}, nil
		}
		return nil, nil
	})

	viewerHandler := auth.RequireRole([]string{"admin", "viewer"}, func(w http.ResponseWriter, r *http.Request) {
		c := ClaimsFromContext(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{"user": c.Username, "role": c.Role, "scopes": c.SiteScopes})
	})
	adminHandler := auth.RequireRole([]string{"admin"}, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "admin"})
	})

	// 1. Valid X-API-Key authenticates and propagates Role + SiteScopes
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	req1.Header.Set("X-API-Key", plain)
	rec1 := httptest.NewRecorder()
	viewerHandler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-API-Key, got %d (%s)", rec1.Code, rec1.Body.String())
	}
	if !strings.Contains(rec1.Body.String(), "room-1") {
		t.Fatalf("expected site scope room-1 in claims, got %s", rec1.Body.String())
	}

	// 2. Valid Authorization: Bearer sw_pat_... also works
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	req2.Header.Set("Authorization", "Bearer "+plain)
	rec2 := httptest.NewRecorder()
	viewerHandler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with Bearer sw_pat_, got %d", rec2.Code)
	}

	// 3. RBAC enforced: viewer API token gets 403 on admin route
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/system/api-tokens", nil)
	req3.Header.Set("X-API-Key", plain)
	rec3 := httptest.NewRecorder()
	adminHandler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer API token on admin route, got %d", rec3.Code)
	}

	// 4. Invalid sw_pat_ rejected with 401 even when demo fallback is active
	auth.SetDemoNoAuth(&Claims{UserID: "demo", Username: "demo", Role: "admin"})
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	req4.Header.Set("X-API-Key", "sw_pat_revoked_or_invalid")
	rec4 := httptest.NewRecorder()
	viewerHandler.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid sw_pat_ token, got %d", rec4.Code)
	}
}

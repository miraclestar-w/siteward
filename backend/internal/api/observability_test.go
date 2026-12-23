package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsEndpointAndRequestIDMiddleware(t *testing.T) {
	auth := NewAuthManager("test-jwt-secret-1234567890", "test-peer-secret-123456")
	srv := NewServer(nil, nil, nil, nil, nil, auth, "", "", false, false, nil)
	h := srv.Handler()

	// 1. Open scrape when METRICS_TOKEN is not configured + X-Request-ID generation
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on open /metrics, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Fatalf("unexpected metrics Content-Type: %q", ct)
	}
	if reqID := rec.Header().Get("X-Request-ID"); reqID == "" {
		t.Fatal("expected X-Request-ID header on response")
	}
	if !strings.Contains(rec.Body.String(), "siteward_process_uptime_seconds") {
		t.Fatalf("expected uptime metric in response, got:\n%s", rec.Body.String())
	}

	// 2. Enable METRICS_TOKEN -> anonymous request must be rejected with 401
	srv.SetMetricsToken("prom-scrape-secret-999")
	reqUnauth := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqUnauth.Header.Set("X-Request-ID", "trace-metrics-01")
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when METRICS_TOKEN set without credentials, got %d", recUnauth.Code)
	}
	if recUnauth.Header().Get("X-Request-ID") != "trace-metrics-01" {
		t.Fatalf("expected client X-Request-ID propagated, got %q", recUnauth.Header().Get("X-Request-ID"))
	}

	// 3. Dedicated Bearer METRICS_TOKEN succeeds
	reqTok := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqTok.Header.Set("Authorization", "Bearer prom-scrape-secret-999")
	recTok := httptest.NewRecorder()
	h.ServeHTTP(recTok, reqTok)
	if recTok.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid METRICS_TOKEN, got %d", recTok.Code)
	}
	// Previous requests should already be counted in HTTP metrics
	if !strings.Contains(recTok.Body.String(), `siteward_http_requests_total{method="GET",route="/metrics",status="401"} 1`) {
		t.Fatalf("expected 401 metrics scrape recorded in counter, got:\n%s", recTok.Body.String())
	}

	// 4. Peer secret succeeds
	reqPeer := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqPeer.Header.Set("X-Cluster-Secret", "test-peer-secret-123456")
	recPeer := httptest.NewRecorder()
	h.ServeHTTP(recPeer, reqPeer)
	if recPeer.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-Cluster-Secret, got %d", recPeer.Code)
	}

	// 5. Non-admin JWT is rejected, admin JWT succeeds
	viewerTok, err := auth.SignToken("u1", "viewer", "Viewer", "viewer", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	reqViewer := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqViewer.Header.Set("Authorization", "Bearer "+viewerTok)
	recViewer := httptest.NewRecorder()
	h.ServeHTTP(recViewer, reqViewer)
	if recViewer.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for non-admin JWT on /metrics, got %d", recViewer.Code)
	}

	adminTok, err := auth.SignToken("u2", "admin", "Admin", "admin", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	reqAdmin := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+adminTok)
	recAdmin := httptest.NewRecorder()
	h.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin JWT on /metrics, got %d", recAdmin.Code)
	}
}

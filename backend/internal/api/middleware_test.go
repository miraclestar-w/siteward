package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoverPanicMiddleware(t *testing.T) {
	h := recoverPanic(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom-test-panic")
	}))
	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "internal server error") {
		t.Fatalf("expected sanitized json error, got %q", rec.Body.String())
	}
}

func TestGzipMiddlewareCompressesJSONAndSkipsBinary(t *testing.T) {
	h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json" {
			writeJSON(w, http.StatusOK, map[string]string{"msg": strings.Repeat("siteward-governance-", 20)})
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("PK\x03\x04dummyzip"))
	}))

	// Compressible JSON response
	req := httptest.NewRequest(http.MethodGet, "/json", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", rec.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader failed: %v", err)
	}
	defer func() { _ = gr.Close() }()
	plain, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("gzip read failed: %v", err)
	}
	if !strings.Contains(string(plain), "siteward-governance-") {
		t.Fatalf("unexpected decoded body: %q", string(plain))
	}

	// Pre-compressed ZIP must NOT be double-compressed
	reqZip := httptest.NewRequest(http.MethodGet, "/zip", nil)
	reqZip.Header.Set("Accept-Encoding", "gzip")
	recZip := httptest.NewRecorder()
	h.ServeHTTP(recZip, reqZip)
	if recZip.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected no gzip for application/zip, got %q", recZip.Header().Get("Content-Encoding"))
	}
	if recZip.Body.String() != "PK\x03\x04dummyzip" {
		t.Fatalf("zip body altered: %q", recZip.Body.String())
	}
}

func TestWriteETagJSONConditional304(t *testing.T) {
	payload := map[string]any{"items": []string{"sw-1", "fw-1"}}

	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	rec1 := httptest.NewRecorder()
	writeETagJSON(rec1, req1, "private, max-age=60", payload)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	writeETagJSON(rec2, req2, "private, max-age=60", payload)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("expected empty body on 304, got %d bytes", rec2.Body.Len())
	}
}

func TestLimitRequestBodyRejectsOversizedJSONAndAllowsUploads(t *testing.T) {
	h := limitRequestBody(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
	}))

	// 1. Oversized standard JSON POST (> 4 MiB) rejected immediately with 413
	bigPayload := strings.Repeat("a", int(defaultMaxJSONBodyBytes)+128)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/incidents", strings.NewReader(bigPayload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized JSON payload, got %d", rec.Code)
	}

	// 2. Normal JSON POST passes
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/incidents", strings.NewReader(`{"title":"ok"}`))
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for normal JSON payload, got %d", recOK.Code)
	}

	// 3. Large upload route bypasses the 4 MiB JSON limit (handlers enforce their own dedicated cap)
	reqUp := httptest.NewRequest(http.MethodPost, "/api/v1/system/backup/verify", strings.NewReader(bigPayload))
	reqUp.Header.Set("Content-Type", "application/octet-stream")
	recUp := httptest.NewRecorder()
	h.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusOK {
		t.Fatalf("expected 200 bypass on backup verify route, got %d", recUp.Code)
	}
}

func TestCSRFOriginGuardBlocksCrossSiteCookieMutations(t *testing.T) {
	allowed := map[string]bool{"https://ui.siteward.local": true}
	h := csrfOriginGuard(allowed)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
	}))

	// 1. Cross-origin POST with session cookie -> 403
	reqBad := httptest.NewRequest(http.MethodPost, "https://api.siteward.local/api/v1/devices", nil)
	reqBad.AddCookie(&http.Cookie{Name: "dcim_token", Value: "jwt-cookie-val"})
	reqBad.Header.Set("Origin", "https://evil.example.com")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin cookie POST, got %d", recBad.Code)
	}

	// 2. Cross-site Sec-Fetch-Site without Origin header -> 403
	reqSFS := httptest.NewRequest(http.MethodDelete, "https://api.siteward.local/api/v1/devices/1", nil)
	reqSFS.AddCookie(&http.Cookie{Name: "dcim_token", Value: "jwt-cookie-val"})
	reqSFS.Header.Set("Sec-Fetch-Site", "cross-site")
	recSFS := httptest.NewRecorder()
	h.ServeHTTP(recSFS, reqSFS)
	if recSFS.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Sec-Fetch-Site: cross-site cookie DELETE, got %d", recSFS.Code)
	}

	// 3. Same-host origin POST with session cookie -> 200
	reqSame := httptest.NewRequest(http.MethodPost, "https://api.siteward.local/api/v1/devices", nil)
	reqSame.AddCookie(&http.Cookie{Name: "dcim_token", Value: "jwt-cookie-val"})
	reqSame.Header.Set("Origin", "https://api.siteward.local")
	recSame := httptest.NewRecorder()
	h.ServeHTTP(recSame, reqSame)
	if recSame.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-host cookie POST, got %d", recSame.Code)
	}

	// 4. Explicitly allowlisted origin POST with session cookie -> 200
	reqAllow := httptest.NewRequest(http.MethodPost, "https://api.siteward.local/api/v1/devices", nil)
	reqAllow.AddCookie(&http.Cookie{Name: "dcim_token", Value: "jwt-cookie-val"})
	reqAllow.Header.Set("Origin", "https://ui.siteward.local")
	recAllow := httptest.NewRecorder()
	h.ServeHTTP(recAllow, reqAllow)
	if recAllow.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowlisted origin cookie POST, got %d", recAllow.Code)
	}

	// 5. Explicit X-API-Key cross-origin POST (immune to ambient cookie CSRF) -> 200
	reqKey := httptest.NewRequest(http.MethodPost, "https://api.siteward.local/api/v1/devices", nil)
	reqKey.AddCookie(&http.Cookie{Name: "dcim_token", Value: "jwt-cookie-val"})
	reqKey.Header.Set("X-API-Key", "sw_pat_dummy")
	reqKey.Header.Set("Origin", "https://evil.example.com")
	recKey := httptest.NewRecorder()
	h.ServeHTTP(recKey, reqKey)
	if recKey.Code != http.StatusOK {
		t.Fatalf("expected 200 for explicit X-API-Key request, got %d", recKey.Code)
	}
}

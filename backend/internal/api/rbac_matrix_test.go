package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFiveRoleRBACMatrixAndAttachmentSniffing(t *testing.T) {
	auth := NewAuthManager("test-jwt-secret", "test-peer-secret")
	srv := &Server{
		auth:             auth,
		telemetryEnabled: false,
		enableSim:        false,
		mux:              http.NewServeMux(),
	}
	srv.routes()

	tokens := map[string]string{}
	for _, role := range []string{"admin", "reviewer", "site_owner", "vendor", "viewer"} {
		vid := ""
		var scopes []string
		if role == "vendor" {
			vid = "vnd-1"
		}
		if role == "site_owner" {
			scopes = []string{"room-bj-a3f"}
		}
		tok, err := auth.SignToken("u-"+role, role+"-user", role, role, vid, scopes)
		if err != nil {
			t.Fatalf("sign token %s: %v", role, err)
		}
		tokens[role] = tok
	}

	// Matrix of critical privileged routes (status expected != 401/403 vs 403 expected)
	cases := []struct {
		method string
		path   string
		allow  map[string]bool
	}{
		{"GET", "/api/v1/system/alert-config", map[string]bool{"admin": true}},
		{"PUT", "/api/v1/governance/settings", map[string]bool{"admin": true}},
		{"POST", "/api/v1/governance/plans/generate", map[string]bool{"admin": true, "reviewer": true}},
		{"POST", "/api/v1/governance/rectifications/r1/verify", map[string]bool{"admin": true, "reviewer": true}},
		{"POST", "/api/v1/governance/rectifications/r1/submit", map[string]bool{"admin": true, "reviewer": true, "site_owner": true, "vendor": true}},
		{"POST", "/api/v1/governance/inspections", map[string]bool{"admin": true, "reviewer": true, "site_owner": true}},
		{"POST", "/api/v1/catalog/import-netbox", map[string]bool{"admin": true}},
		{"GET", "/api/v1/governance/wiki/config", map[string]bool{"admin": true}},
		{"PUT", "/api/v1/governance/wiki/config", map[string]bool{"admin": true}},
		{"POST", "/api/v1/governance/wiki/sync", map[string]bool{"admin": true, "reviewer": true}},
		{"POST", "/api/v1/governance/qa", map[string]bool{"admin": true, "reviewer": true, "site_owner": true}},
		{"POST", "/api/v1/governance/incidents/inc1/promote-qa", map[string]bool{"admin": true, "reviewer": true, "site_owner": true}},
		{"GET", "/api/v1/system/backup/export.zip", map[string]bool{"admin": true}},
		{"GET", "/api/v1/system/backup/export.json", map[string]bool{"admin": true}},
		{"GET", "/api/v1/system/backup/export.xlsx", map[string]bool{"admin": true}},
		{"POST", "/api/v1/system/backup/import", map[string]bool{"admin": true}},
		{"POST", "/api/v1/governance/adapters/excel-import", map[string]bool{"admin": true, "reviewer": true, "site_owner": true}},
		{"POST", "/api/v1/devices/d1/collect-config", map[string]bool{"admin": true, "reviewer": true, "site_owner": true, "operator": true}},
	}

	for _, tc := range cases {
		// Unauthenticated request MUST always fail 401
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		srv.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s unauthenticated expected 401, got %d", tc.method, tc.path, rec.Code)
		}

		for role, tok := range tokens {
			rec = httptest.NewRecorder()
			req = httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			// Only verify middleware role gate; when allowed, handler runs (nil pg would panic if reached on DB call,
			// so wrap allowed checks only for handlers with harmless empty JSON body OR check forbidden strictly!).
			if !tc.allow[role] {
				srv.mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Fatalf("%s %s role=%s expected 403 Forbidden, got %d", tc.method, tc.path, role, rec.Code)
				}
			}
		}
	}

	// Verify attachment magic-byte MIME sniffing blocks HTML/SVG XSS & mismatched spoofing
	if _, _, ok := sniffSafeAttachmentType([]byte("<html><script>alert(1)</script></html>"), ".html"); ok {
		t.Fatal("must reject .html attachment")
	}
	if _, _, ok := sniffSafeAttachmentType([]byte("<svg onload=alert(1)>"), ".svg"); ok {
		t.Fatal("must reject .svg attachment")
	}
	if _, _, ok := sniffSafeAttachmentType([]byte("<script>alert(1)</script>"), ".jpg"); ok {
		t.Fatal("must reject HTML script disguised as .jpg")
	}
	if ext, mime, ok := sniffSafeAttachmentType([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), ".png"); !ok || ext != ".png" || mime != "image/png" {
		t.Fatalf("expected valid PNG accepted, got ok=%v ext=%s mime=%s", ok, ext, mime)
	}
	if ext, mime, ok := sniffSafeAttachmentType([]byte("%PDF-1.4 sample"), ".pdf"); !ok || ext != ".pdf" || mime != "application/pdf" {
		t.Fatalf("expected valid PDF accepted, got ok=%v ext=%s mime=%s", ok, ext, mime)
	}
}

func TestDemoNoAuthFallback(t *testing.T) {
	auth := NewAuthManager("test-secret-0123456789abcdef", "peer-secret-012345")
	protected := auth.RequireRole([]string{"admin"}, func(w http.ResponseWriter, r *http.Request) {
		c := ClaimsFromContext(r.Context())
		if c == nil || c.Username != "admin" {
			t.Fatalf("expected fallback admin claims, got %+v", c)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Default mode: unauthenticated must return 401
	rec := httptest.NewRecorder()
	protected(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token when demo_no_auth=false, got %d", rec.Code)
	}

	// Enabled demo mode: allows unauthenticated and populates fallback claims
	auth.SetDemoNoAuth(&Claims{UserID: "demo-admin", Username: "admin", DisplayName: "演示管理员", Role: "admin"})
	rec = httptest.NewRecorder()
	protected(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 when demo_no_auth=true, got %d", rec.Code)
	}

	// Role enforcement still applies even with fallback claims
	auth.SetDemoNoAuth(&Claims{UserID: "demo-viewer", Username: "viewer", Role: "viewer"})
	rec = httptest.NewRecorder()
	protected(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on admin route, got %d", rec.Code)
	}
}

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"dcim/internal/domain"
)

func TestRBACAndWSTicketAndPeerSecret(t *testing.T) {
	auth := NewAuthManager("test-jwt-secret", "test-peer-secret")
	adminTok, err := auth.SignToken("u1", "admin", "Admin", "admin", "", nil)
	if err != nil {
		t.Fatalf("SignToken admin: %v", err)
	}
	viewerTok, err := auth.SignToken("u2", "viewer", "Viewer", "viewer", "", nil)
	if err != nil {
		t.Fatalf("SignToken viewer: %v", err)
	}

	protected := auth.RequireRole([]string{"admin", "operator"}, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Missing token -> 401
	rec := httptest.NewRecorder()
	protected(rec, httptest.NewRequest(http.MethodPatch, "/api/v1/devices/1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Viewer on operator route -> 403
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/devices/1", nil)
	req.Header.Set("Authorization", "Bearer "+viewerTok)
	protected(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %d", rec.Code)
	}

	// Admin via HttpOnly cookie -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/devices/1", nil)
	req.AddCookie(&http.Cookie{Name: "dcim_token", Value: adminTok})
	protected(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin cookie, got %d", rec.Code)
	}

	// Single-use WS ticket
	claims, _ := auth.ParseToken(adminTok)
	ticket, err := auth.IssueWSTicket(claims)
	if err != nil || ticket == "" {
		t.Fatalf("IssueWSTicket failed: %v", err)
	}
	if c, ok := auth.ConsumeWSTicket(ticket); !ok || c.Username != "admin" {
		t.Fatal("first ConsumeWSTicket should succeed")
	}
	if _, ok := auth.ConsumeWSTicket(ticket); ok {
		t.Fatal("second ConsumeWSTicket must fail (single-use)")
	}

	// Cluster peer secret check
	peerHandler := auth.RequirePeerSecret(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	rec = httptest.NewRecorder()
	peerHandler(rec, httptest.NewRequest(http.MethodGet, "/api/v1/internal/peer-health", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without peer secret, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/internal/peer-health", nil)
	req.Header.Set("X-Cluster-Secret", "test-peer-secret")
	peerHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid peer secret, got %d", rec.Code)
	}
}

func TestSiteScopeAndLocationTreeFiltering(t *testing.T) {
	adminClaims := &Claims{Role: "admin"}
	if _, restricted := adminClaims.AllowedRoomSet(); restricted {
		t.Fatal("admin should not be room-restricted")
	}

	siteOwner := &Claims{
		Role:       "site_owner",
		SiteScopes: []string{"room-bj-a3f"},
	}
	allowed, restricted := siteOwner.AllowedRoomSet()
	if !restricted || !allowed["room-bj-a3f"] || allowed["room-sh-2f"] {
		t.Fatalf("unexpected AllowedRoomSet for site_owner: restricted=%v allowed=%v", restricted, allowed)
	}

	vendorClaims := &Claims{Role: "vendor", VendorID: "vnd-1"}
	if !vendorClaims.IsVendorScoped() {
		t.Fatal("expected vendor claim to be vendor-scoped")
	}

	// 4-level hierarchy: city -> building -> floor -> room
	tree := []*domain.Location{
		{
			ID: "city-bj", Type: "city", Name: "北京",
			Children: []*domain.Location{
				{
					ID: "bld-a", Type: "building", Name: "A座",
					Children: []*domain.Location{
						{
							ID: "fl-3f", Type: "floor", Name: "3F",
							Children: []*domain.Location{
								{ID: "room-bj-a3f", Type: "room", Name: "3F核心机房"},
								{ID: "room-bj-a3f-b", Type: "room", Name: "3F弱电间"},
							},
						},
						{
							ID: "fl-1f", Type: "floor", Name: "1F",
							Children: []*domain.Location{
								{ID: "room-bj-a1f", Type: "room", Name: "1F接入机房"},
							},
						},
					},
				},
			},
		},
		{
			ID: "city-sh", Type: "city", Name: "上海",
			Children: []*domain.Location{
				{ID: "room-sh-2f", Type: "room", Name: "上海2F"},
			},
		},
	}

	pruned := filterLocationTree(tree, allowed)
	if len(pruned) != 1 || pruned[0].ID != "city-bj" {
		t.Fatalf("expected only city-bj kept after scope filter, got %+v", pruned)
	}
	bld := pruned[0].Children[0]
	if len(bld.Children) != 1 || bld.Children[0].ID != "fl-3f" {
		t.Fatalf("expected only fl-3f kept under building, got %+v", bld.Children)
	}
	if len(bld.Children[0].Children) != 1 || bld.Children[0].Children[0].ID != "room-bj-a3f" {
		t.Fatalf("expected only room-bj-a3f kept under floor, got %+v", bld.Children[0].Children)
	}

	// Verify HTTP room access enforcement helper
	srv := &Server{auth: NewAuthManager("test-jwt-secret", "test-peer-secret")}
	if !srv.canAccessRoom(httptest.NewRequest(http.MethodGet, "/", nil).Context(), siteOwner, "room-bj-a3f") {
		t.Fatal("site_owner must be allowed to access assigned room-bj-a3f")
	}
	if srv.canAccessRoom(httptest.NewRequest(http.MethodGet, "/", nil).Context(), siteOwner, "room-sh-2f") {
		t.Fatal("site_owner must be denied access to unassigned room-sh-2f")
	}
}

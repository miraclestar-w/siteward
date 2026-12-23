package api

import (
	"strings"
	"testing"
	"time"
)

func TestSSOStateSignAndVerify(t *testing.T) {
	srv := &Server{
		auth: &AuthManager{secret: []byte("test-secret-key-for-sso-state-signing")},
	}
	valid := srv.signSSOState("oidc", "nonce1234", time.Now().Add(5*time.Minute).Unix())
	if err := srv.verifySSOState(valid, "oidc"); err != nil {
		t.Fatalf("expected valid state, got %v", err)
	}
	if err := srv.verifySSOState(valid, "feishu"); err == nil {
		t.Fatal("expected provider mismatch error")
	}
	expired := srv.signSSOState("oidc", "nonce1234", time.Now().Add(-1*time.Minute).Unix())
	if err := srv.verifySSOState(expired, "oidc"); err == nil {
		t.Fatal("expected expired state error")
	}
	if err := srv.verifySSOState(valid+"tampered", "oidc"); err == nil {
		t.Fatal("expected tampered state error")
	}
}

func TestAllowedRoomSetRBACScoping(t *testing.T) {
	// Admin is never restricted even if SiteScopes has entries
	admin := &Claims{Role: "admin", SiteScopes: []string{"rm-1"}}
	if _, restricted := admin.AllowedRoomSet(); restricted {
		t.Fatal("admin should never be room-restricted")
	}

	// site_owner is always restricted, even when SiteScopes is empty
	ownerEmpty := &Claims{Role: "site_owner"}
	if rooms, restricted := ownerEmpty.AllowedRoomSet(); !restricted || len(rooms) != 0 {
		t.Fatalf("site_owner with empty scopes must be restricted to empty set, got (%v, %v)", rooms, restricted)
	}

	// reviewer without SiteScopes has global review access
	revGlobal := &Claims{Role: "reviewer"}
	if _, restricted := revGlobal.AllowedRoomSet(); restricted {
		t.Fatal("reviewer without SiteScopes should be unrestricted")
	}

	// reviewer or viewer WITH explicit SiteScopes must be restricted to assigned rooms
	revScoped := &Claims{Role: "reviewer", SiteScopes: []string{"rm-bj", "rm-sh"}}
	rooms, restricted := revScoped.AllowedRoomSet()
	if !restricted || !rooms["rm-bj"] || !rooms["rm-sh"] || rooms["rm-gz"] {
		t.Fatalf("scoped reviewer must only allow assigned rooms, got (%v, %v)", rooms, restricted)
	}

	viewerScoped := &Claims{Role: "viewer", SiteScopes: []string{"rm-sz"}}
	vRooms, vRestricted := viewerScoped.AllowedRoomSet()
	if !vRestricted || !vRooms["rm-sz"] || vRooms["rm-bj"] {
		t.Fatalf("scoped viewer must only allow assigned rooms, got (%v, %v)", vRooms, vRestricted)
	}
}

func TestReportScopeKeyAndCSVCellSanitization(t *testing.T) {
	srv := &Server{}
	if got := srv.reportScopeKey(&Claims{UserID: "u-admin", Role: "admin", SiteScopes: []string{"rm-1"}}); got != "global" {
		t.Fatalf("expected admin scope key global, got %q", got)
	}
	if got := srv.reportScopeKey(&Claims{UserID: "u-rev", Role: "reviewer", SiteScopes: []string{"rm-1"}}); got != "reviewer:u-rev" {
		t.Fatalf("expected scoped reviewer isolated key, got %q", got)
	}
	if got := srv.reportScopeKey(&Claims{UserID: "u-rev2", Role: "reviewer"}); got != "global" {
		t.Fatalf("expected global reviewer key, got %q", got)
	}
	if got := srv.reportScopeKey(&Claims{UserID: "u-v", Role: "vendor", VendorID: "v-1"}); got != "vendor:v-1" {
		t.Fatalf("expected vendor key, got %q", got)
	}
	if got := sanitizeCSVCell(`=HYPERLINK("http://evil")`); !strings.HasPrefix(got, "'=") {
		t.Fatalf("expected formula neutralization, got %q", got)
	}
	if got := sanitizeCSVCell("normal_text"); got != "normal_text" {
		t.Fatalf("expected normal text untouched, got %q", got)
	}
}

func TestExtractClaimStringSlice(t *testing.T) {
	claims := map[string]any{
		"groups":      []any{"ops-viewer", "noc-reviewer"},
		"roles_csv":   "site-ops, admin-team ",
		"departments": []any{map[string]any{"name": "beijing-ops"}, map[string]any{"id": "dept-42"}},
	}
	g := extractClaimStringSlice(claims, "groups")
	if len(g) != 2 || g[1] != "noc-reviewer" {
		t.Fatalf("unexpected array groups: %v", g)
	}
	csv := extractClaimStringSlice(claims, "roles_csv")
	if len(csv) != 2 || csv[0] != "site-ops" || csv[1] != "admin-team" {
		t.Fatalf("unexpected csv roles: %v", csv)
	}
	depts := extractClaimStringSlice(claims, "departments")
	if len(depts) != 2 || depts[0] != "beijing-ops" || depts[1] != "dept-42" {
		t.Fatalf("unexpected object array departments: %v", depts)
	}
}

package api

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/store"
	"dcim/internal/testpg"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLiveScopedReviewerSnapshotVisibility(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := store.NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", store.DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprint(time.Now().UnixNano())
	var a, b, user, admin string
	for _, item := range []struct {
		code   string
		target *string
	}{{"SCOPE-A-" + suffix, &a}, {"SCOPE-B-" + suffix, &b}} {
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic scope room','room') RETURNING id::text`, item.code).Scan(item.target); err != nil {
			t.Fatal(err)
		}
	}
	keys := []string{"scope-a-" + suffix, "scope-b-" + suffix, "global-" + suffix, "legacy-" + suffix}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, item := range []struct {
			sql   string
			value any
		}{{`DELETE FROM monthly_report_snapshots WHERE scope_key=ANY($1)`, keys}, {`DELETE FROM user_location_scopes WHERE user_id::text=ANY($1)`, []string{user, admin}}, {`DELETE FROM users WHERE id::text=ANY($1)`, []string{user, admin}}, {`DELETE FROM locations WHERE id::text=ANY($1)`, []string{a, b}}} {
			if _, err := pg.Pool.Exec(cleanup, item.sql, item.value); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}()
	for _, item := range []struct {
		username, role string
		target         *string
	}{{"scope-review-" + suffix, "reviewer", &user}, {"scope-admin-" + suffix, "admin", &admin}} {
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO users(username,password_hash,display_name,role,is_active) VALUES($1,'synthetic-unused-hash','Synthetic scope user',$2,true) RETURNING id::text`, item.username, item.role).Scan(item.target); err != nil {
			t.Fatal(err)
		}
	}
	scopeA := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{a: true}}
	scopeB := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{b: true}}
	visible, err := pg.SaveMonthlyReportSnapshotScoped(ctx, &domain.MonthlyReport{Month: "2099-01", Markdown: "visible A"}, "fixture", keys[0], scopeA)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := pg.SaveMonthlyReportSnapshotScoped(ctx, &domain.MonthlyReport{Month: "2099-01", Markdown: "hidden B"}, "fixture", keys[1], scopeB)
	if err != nil {
		t.Fatal(err)
	}
	global, err := pg.SaveMonthlyReportSnapshot(ctx, &domain.MonthlyReport{Month: "2099-01", Markdown: "global content"}, "fixture", keys[2])
	if err != nil {
		t.Fatal(err)
	}
	var legacy string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO monthly_report_snapshots(month,version,scope_key,generated_by,title,markdown,stats_json) VALUES('2099-01',1,$1,'fixture','legacy','legacy content','{}') RETURNING id::text`, keys[3]).Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	auth := NewAuthManager("synthetic-scope-regression-secret-012345", "synthetic-peer-secret")
	server := NewServer(pg, nil, nil, nil, nil, auth, "", "", false, false, nil)
	request := func(userID, role string, locations []string) map[string]bool {
		t.Helper()
		token, err := auth.SignToken(userID, "fixture", "Fixture", role, "", locations)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/governance/reports/monthly/snapshots", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		server.Handler().ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("HTTP %d: %s", res.Code, res.Body.String())
		}
		var body struct {
			Items []domain.MonthlyReportSnapshot `json:"items"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		ids := map[string]bool{}
		for _, snapshot := range body.Items {
			ids[snapshot.ID] = true
		}
		return ids
	}
	for _, item := range []struct{ location, allowed, denied string }{{a, visible.ID, hidden.ID}, {b, hidden.ID, visible.ID}} {
		ids := request(user, "reviewer", []string{item.location})
		if !ids[item.allowed] || ids[item.denied] || ids[global.ID] || ids[legacy] {
			t.Fatalf("scoped reviewer leaked or lost snapshot: %v", ids)
		}
	}
	t.Run("dashboard management follows current scope", func(t *testing.T) {
		call := func(method, route, location string) *httptest.ResponseRecorder {
			t.Helper()
			token, err := auth.SignToken(user, "fixture", "Fixture", "reviewer", "", []string{location})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(method, "/api/v1/governance/snapshots"+route, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			res := httptest.NewRecorder()
			server.Handler().ServeHTTP(res, req)
			return res
		}
		create := call("POST", "", a)
		var snap domain.GovernanceSnapshot
		if create.Code != 201 || json.Unmarshal(create.Body.Bytes(), &snap) != nil || snap.ID == "" {
			t.Fatalf("create HTTP %d", create.Code)
		}
		defer func() {
			if _, err := pg.Pool.Exec(ctx, "DELETE FROM governance_snapshots WHERE id=$1", snap.ID); err != nil {
				t.Error(err)
			}
		}()
		for _, loc := range []string{a, b} {
			list := call("GET", "", loc)
			var result struct {
				Items []domain.GovernanceSnapshot `json:"items"`
			}
			if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &result) != nil {
				t.Fatalf("list HTTP %d", list.Code)
			}
			found := false
			for _, item := range result.Items {
				found = found || item.ID == snap.ID
			}
			if found != (loc == a) {
				t.Error("dashboard visibility did not follow room scope")
			}
		}
		if call("DELETE", "/"+snap.ID, b).Code != http.StatusNotFound {
			t.Error("out-of-scope dashboard deletion was not rejected")
		}
		public, err := pg.GetGovernanceSnapshotByToken(ctx, snap.ShareToken)
		if err != nil || len(public.Payload) != 2 || public.Payload["overview"] == nil || public.Payload["analytics"] == nil {
			t.Error("public dashboard must retain its original fields only")
		}
		if call("DELETE", "/"+snap.ID, a).Code != http.StatusOK {
			t.Error("authorized deletion failed")
		}
	})
	ids := request(admin, "admin", nil)
	for _, id := range []string{visible.ID, hidden.ID, global.ID, legacy} {
		if !ids[id] {
			t.Fatal("administrator lost legacy snapshot visibility")
		}
	}
	vendorA := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{a: true}, VendorID: "vendor-a"}
	vendorB := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{a: true}, VendorID: "vendor-b"}
	vendorSnapshot, err := pg.SaveMonthlyReportSnapshotScoped(ctx, &domain.MonthlyReport{Month: "2099-01"}, "fixture", keys[0], vendorA)
	if err != nil {
		t.Fatal(err)
	}
	vendorList, err := pg.ListMonthlyReportSnapshotsScoped(ctx, keys[0], vendorB)
	if err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range vendorList {
		if snapshot.ID == vendorSnapshot.ID {
			t.Fatal("vendor snapshot crossed vendor scope")
		}
	}
}

func TestLiveWikiSharedPagesRequireGlobalScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg, err := store.NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", store.DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("custom/scope-%d", time.Now().UnixNano())
	if _, err := pg.SaveManualWikiPage(ctx, key, "05-月报归档", "Synthetic report", "Global fixture", "fixture"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, stmt := range []string{
			"DELETE FROM wiki_page_versions WHERE doc_key=$1", "DELETE FROM wiki_sync_pages WHERE doc_key=$1",
		} {
			if _, err := pg.Pool.Exec(ctx, stmt, key); err != nil {
				t.Error(err)
			}
		}
	}()
	auth := NewAuthManager("synthetic-wiki-regression-secret-012345", "synthetic-peer-secret")
	server := NewServer(pg, nil, nil, nil, nil, auth, "", "", false, false, nil)
	for _, tc := range []struct {
		role   string
		scopes []string
		shared bool
	}{
		{"admin", nil, true}, {"reviewer", nil, true}, {"reviewer", []string{"00000000-0000-0000-0000-000000000001"}, false}, {"site_owner", nil, false},
	} {
		var userID string
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO users(username,password_hash,display_name,role,is_active) VALUES($1,'synthetic-unused-hash','Wiki fixture',$2,true) RETURNING id::text`, fmt.Sprintf("wiki-%d", time.Now().UnixNano()), tc.role).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := pg.Pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID); err != nil {
				t.Error(err)
			}
		}()
		token, err := auth.SignToken(userID, "fixture", "Fixture", tc.role, "", tc.scopes)
		if err != nil {
			t.Fatal(err)
		}
		request := func(method, route string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, "/api/v1/governance/wiki/"+route, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			res := httptest.NewRecorder()
			server.Handler().ServeHTTP(res, req)
			return res
		}
		overview := request("GET", "overview")
		var payload domain.WikiOverviewPayload
		if overview.Code != http.StatusOK || json.Unmarshal(overview.Body.Bytes(), &payload) != nil {
			t.Fatalf("%s overview HTTP %d", tc.role, overview.Code)
		}
		var shared, live bool
		for _, page := range payload.Pages {
			shared = shared || page.DocKey == key
			live = live || page.DocKey == "05-reports/monthly-reports"
		}
		if shared != tc.shared || !live || payload.SharedAccess != tc.shared {
			t.Errorf("%s: shared=%v live=%v, want shared=%v and live page", tc.role, shared, live, tc.shared)
		}
		history := request("GET", "pages/versions?doc_key="+key)
		if tc.shared {
			if history.Code != http.StatusOK {
				t.Errorf("%s global history HTTP %d", tc.role, history.Code)
			}
			continue
		}
		if history.Code != http.StatusForbidden || request("GET", "pages/versions?doc_key=05-reports/monthly-reports").Code != http.StatusForbidden {
			t.Errorf("%s: shared history must be forbidden", tc.role)
		}
		for _, op := range []struct{ method, route string }{{"POST", "sync"}, {"PUT", "pages"}, {"POST", "pages/reset"}} {
			if request(op.method, op.route).Code != http.StatusForbidden {
				t.Errorf("%s: shared wiki %s must be forbidden", tc.role, op.route)
			}
		}
		if len(payload.Runs) != 0 {
			t.Errorf("%s: shared sync log exposed", tc.role)
		}
	}
}

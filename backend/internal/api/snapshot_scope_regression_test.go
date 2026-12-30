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

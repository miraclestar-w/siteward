package store

import (
	"context"
	"dcim/internal/domain"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestLiveOverviewScopesAndPlanMetadata(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	defer pg.Close()
	suffix := fmt.Sprint(time.Now().UnixNano())
	var site, a, b string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic scoped site','site') RETURNING id::text`, "FIX-SITE-"+suffix).Scan(&site); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		code string
		id   *string
	}{{"FIX-A-" + suffix, &a}, {"FIX-B-" + suffix, &b}} {
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type,parent_id) VALUES($1,'Synthetic scope room','room',$2) RETURNING id::text`, item.code, site).Scan(item.id); err != nil {
			t.Fatal(err)
		}
	}
	va := &domain.Vendor{Code: "FIX-VA-" + suffix, Name: "Synthetic vendor A", ServiceType: "network_hw"}
	vb := &domain.Vendor{Code: "FIX-VB-" + suffix, Name: "Synthetic vendor B", ServiceType: "network_hw"}
	if err := pg.CreateVendor(ctx, va); err != nil {
		t.Fatal(err)
	}
	if err := pg.CreateVendor(ctx, vb); err != nil {
		t.Fatal(err)
	}
	planCodes := []string{"FIX-HIDDEN-" + suffix, "FIX-MIXED-" + suffix}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, item := range []struct {
			sql   string
			value any
		}{{`DELETE FROM inspection_plans WHERE code=ANY($1)`, planCodes}, {`DELETE FROM rectifications WHERE location_id::text=ANY($1)`, []string{a, b}}, {`DELETE FROM racks WHERE room_id::text=ANY($1)`, []string{a, b}}, {`DELETE FROM locations WHERE id::text=$1`, site}, {`DELETE FROM vendors WHERE id::text=ANY($1)`, []string{va.ID, vb.ID}}} {
			if _, err := pg.Pool.Exec(cleanup, item.sql, item.value); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}()
	for _, item := range []struct{ room, vendor string }{{a, va.ID}, {a, vb.ID}, {b, vb.ID}} {
		vendor := item.vendor
		if err := pg.CreateRectification(ctx, &domain.Rectification{LocationID: item.room, VendorID: &vendor, Title: "Synthetic repair", RiskLevel: "high", DueDate: time.Now().AddDate(0, 0, 7).Format("2006-01-02"), CreatedBy: "fixture"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pg.Pool.Exec(ctx, `INSERT INTO racks(room_id,code,name) VALUES($1,'HIDDEN','Synthetic hidden rack')`, b); err != nil {
		t.Fatal(err)
	}
	expanded, err := pg.ExpandLocationScopes(ctx, []string{a})
	if err != nil || !expanded[a] || expanded[b] || expanded[site] {
		t.Fatalf("child assignment granted ancestor/sibling: %v %v", expanded, err)
	}
	scoped := &domain.ScopeFilter{Restricted: true, Locations: expanded}
	overview, err := pg.BuildGovernanceOverview(ctx, false, scoped)
	if err != nil || overview.OpenRectifications != 2 || overview.TotalWorkplaces != 1 || overview.Workplaces[0].RackCount != 0 || overview.Workplaces[0].RoomCount != 1 || overview.Workplaces[0].PrimaryRoomID != a {
		t.Fatalf("room scope leaked: %+v %v", overview, err)
	}
	locations, err := pg.VendorGovernanceLocations(ctx, va.ID)
	if err != nil {
		t.Fatal(err)
	}
	vendorOverview, err := pg.BuildGovernanceOverview(ctx, false, &domain.ScopeFilter{Restricted: true, Locations: locations, VendorID: va.ID})
	if err != nil || vendorOverview.OpenRectifications != 1 {
		t.Fatalf("vendor counts leaked: %+v %v", vendorOverview, err)
	}
	siteOverview, err := pg.BuildGovernanceOverview(ctx, false, &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{site: true}})
	if err != nil || siteOverview.OpenRectifications != 3 || siteOverview.Workplaces[0].RoomCount != 2 {
		t.Fatal("explicit ancestor scope lost authorized descendants")
	}
	hidden, err := pg.SaveInspectionPlan(ctx, &domain.InspectionPlan{Code: planCodes[0], Month: "2026-12", CandidatePool: []string{"Secret hidden workplace"}, Items: []domain.InspectionPlanItem{{LocationID: b, SelectionReason: "random_sample"}}})
	if err != nil {
		t.Fatal(err)
	}
	mixed, err := pg.SaveInspectionPlan(ctx, &domain.InspectionPlan{Code: planCodes[1], Month: "2026-12", CandidatePool: []string{"Secret hidden workplace"}, Items: []domain.InspectionPlanItem{{LocationID: a, SelectionReason: "random_sample"}, {LocationID: b, SelectionReason: "random_sample"}}})
	if err != nil {
		t.Fatal(err)
	}
	generated, err := pg.GenerateInspectionPlan(ctx, "2026-12", "fixture", 50, 77, scoped)
	if err != nil || len(generated.Items) != 1 || generated.Items[0].LocationID != a {
		t.Fatalf("grouped scoped plan target: %+v %v", generated, err)
	}
	planCodes = append(planCodes, generated.Code)
	plans, err := pg.ListInspectionPlans(ctx, scoped)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	generatedFound := false
	for _, plan := range plans {
		if plan.ID == generated.ID {
			generatedFound = len(plan.Items) == 1 && plan.Items[0].LocationID == a
		}
		if plan.ID == hidden.ID {
			t.Fatal("hidden plan header returned")
		}
		if plan.ID == mixed.ID {
			found = true
			if len(plan.Items) != 1 || plan.Items[0].LocationID != a || len(plan.CandidatePool) != 0 {
				t.Fatal("mixed plan leaked private items/candidates")
			}
		}
	}
	if !generatedFound {
		t.Fatal("new grouped plan was hidden from its creator scope")
	}
	if !found {
		t.Fatal("authorized mixed plan missing")
	}
}
func TestLiveConcurrentMonthlySnapshotVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	defer pg.Close()
	key := fmt.Sprintf("snapshot-concurrent-%d", time.Now().UnixNano())
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := pg.Pool.Exec(cleanup, `DELETE FROM monthly_report_snapshots WHERE scope_key=$1`, key); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	const count = 24
	start := make(chan struct{})
	results := make(chan *domain.MonthlyReportSnapshot, count)
	failures := make(chan error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := pg.SaveMonthlyReportSnapshot(ctx, &domain.MonthlyReport{Month: "2098-01", Markdown: "Synthetic concurrent report"}, "fixture", key)
			if err != nil {
				failures <- err
			} else {
				results <- result
			}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Errorf("concurrent archive: %v", err)
	}
	versions := []int{}
	for result := range results {
		versions = append(versions, result.Version)
	}
	sort.Ints(versions)
	if len(versions) != count {
		t.Fatalf("successful archives=%d want %d", len(versions), count)
	}
	for i, version := range versions {
		if version != i+1 {
			t.Fatalf("versions: %v", versions)
		}
	}
}

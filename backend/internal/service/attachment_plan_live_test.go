package service_test

import (
	"context"
	"dcim/internal/domain"
	"dcim/internal/filestore"
	"dcim/internal/service"
	"dcim/internal/store"
	"dcim/internal/testpg"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestLiveAttachmentBindingAndPlanTransaction(t *testing.T) {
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
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var room string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Synthetic attachment/plan fixture','room') RETURNING id::text`, "PLAN-"+suffix).Scan(&room); err != nil {
		t.Fatal(err)
	}
	var rectID, attID, planID string
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, statement := range []struct{ sql, id string }{{`DELETE FROM attachments WHERE id::text=$1`, attID}, {`DELETE FROM rectifications WHERE id::text=$1`, rectID}, {`DELETE FROM inspection_plans WHERE id::text=$1`, planID}, {`DELETE FROM locations WHERE id::text=$1`, room}} {
			if _, err := pg.Pool.Exec(cleanup, statement.sql, statement.id); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}()
	rect := &domain.Rectification{LocationID: room, Title: "Synthetic repair", RiskLevel: "high", DueDate: time.Now().AddDate(0, 0, 7).Format("2006-01-02"), CreatedBy: "fixture"}
	if err := pg.CreateRectification(ctx, rect); err != nil {
		t.Fatal(err)
	}
	rectID = rect.ID
	attachments := service.NewAttachmentService(pg, filestore.NewAttachments(t.TempDir()))
	identity := service.AttachmentIdentity{Actor: "fixture", Role: "site_owner", Restricted: true, Authorize: func(location string) bool { return location == room }}
	payload := "%PDF-1.4\nsynthetic evidence"
	att, err := attachments.Upload(ctx, identity, service.AttachmentInput{FileName: "evidence.pdf", Size: int64(len(payload)), Reader: strings.NewReader(payload), LocationID: "ignored", EntityType: "rectification", EntityID: rect.ID})
	if err != nil || att.LocationID == nil || *att.LocationID != room {
		t.Fatalf("attachment binding: %+v %v", att, err)
	}
	attID = att.ID
	if err := pg.SubmitRectification(ctx, rect.ID, "fixture", "", "evidence", []string{"/api/v1/governance/attachments/" + att.ID}); err != nil {
		t.Fatalf("evidence not associated with rectification: %v", err)
	}
	download, err := attachments.Download(ctx, identity, att.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(download.Body)
	download.Body.Close()
	if err != nil || string(data) != payload {
		t.Fatal("attachment readback changed")
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{room: true}}
	plans := service.NewInspectionPlanService(pg)
	plan, err := plans.Generate(ctx, domain.InspectionPlanMonth("", time.Now()), "fixture", 50, 77, scope)
	if err != nil || len(plan.Items) != 1 || plan.Items[0].LocationID != room {
		t.Fatalf("scoped plan: %+v %v", plan, err)
	}
	planID = plan.ID
	readback, err := plans.List(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, stored := range readback {
		if stored.ID == plan.ID {
			found = len(stored.Items) == 1 && stored.Items[0].LocationID == room
		}
	}
	if !found {
		t.Fatal("plan persistence/readback failed")
	}
	badCode := "ROLLBACK-" + suffix
	bad := &domain.InspectionPlan{Code: badCode, Month: plan.Month, RiskWeights: domain.DefaultRiskWeights(), Items: []domain.InspectionPlanItem{{LocationID: room, SelectionReason: "random_sample"}, {LocationID: "00000000-0000-0000-0000-000000000000", SelectionReason: "random_sample"}}}
	if _, err := pg.SaveInspectionPlan(ctx, bad); err == nil {
		t.Fatal("invalid plan item accepted")
	}
	var count int
	if err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM inspection_plans WHERE code=$1`, badCode).Scan(&count); err != nil || count != 0 {
		t.Fatal("plan transaction partially committed")
	}
}

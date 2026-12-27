package store

import (
	"context"
	"dcim/internal/domain"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func newChecklistRegressionTemplate(t *testing.T, pg *PGStore, ctx context.Context) *domain.ChecklistTemplate {
	t.Helper()
	tpl := &domain.ChecklistTemplate{Code: fmt.Sprintf("REVIEW-%d", time.Now().UnixNano()), Name: "Synthetic review fixture", Category: "network", Items: []domain.ChecklistItemSpec{{Key: "01", Title: "Evidence fixture"}}}
	if err := pg.CreateChecklist(ctx, tpl); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := pg.Pool.Exec(cleanup, `DELETE FROM checklist_templates WHERE code=$1`, tpl.Code)
		if err != nil {
			t.Errorf("cleanup template: %v", err)
		}
	})
	return tpl
}
func TestLiveInspectionPhotoAdditionsAndRemovals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if err := pg.ApproveChecklist(ctx, tpl.ID, "review-fixture"); err != nil {
		t.Fatal(err)
	}
	var room string
	if err := pg.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE type='room' LIMIT 1`).Scan(&room); err != nil {
		t.Fatal(err)
	}
	ins := &domain.Inspection{LocationID: room, TemplateID: tpl.ID, Inspector: "review-fixture"}
	if err := pg.CreateInspection(ctx, ins); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, err := pg.Pool.Exec(cleanup, `DELETE FROM inspections WHERE id=$1`, ins.ID)
		if err != nil {
			t.Errorf("cleanup inspection: %v", err)
		}
	})
	detail, err := pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil {
		t.Fatal(err)
	}
	item := detail.Items[0]
	// Both clients read the same empty photo list before their uploads finish.
	a := append(append([]string{}, item.PhotoURLs...), "/synthetic/photo-a.jpg")
	b := append(append([]string{}, item.PhotoURLs...), "/synthetic/photo-b.jpg")
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{PhotoURLs: &a}); err != nil {
		t.Fatal(err)
	}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{PhotoURLs: &b}); err != nil {
		t.Fatal(err)
	}
	after, err := pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Items[0].PhotoURLs) != 2 {
		t.Fatalf("both PATCH calls returned success, expected both photos retained, got %v", after.Items[0].PhotoURLs)
	}
	remove := []string{"/synthetic/photo-a.jpg"}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{RemovePhotoURLs: &remove}); err != nil {
		t.Fatal(err)
	}
	additions := []string{"/synthetic/photo-b.jpg", "/synthetic/photo-c.jpg", "/synthetic/photo-c.jpg"}
	remove = []string{"/synthetic/photo-b.jpg"}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{PhotoURLs: &additions, RemovePhotoURLs: &remove}); err != nil {
		t.Fatal(err)
	}
	after, err = pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Items[0].PhotoURLs; len(got) != 1 || got[0] != "/synthetic/photo-c.jpg" {
		t.Fatalf("deduplication and explicit removal: %v", got)
	}
	empty := []string{}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{PhotoURLs: &empty}); err != nil {
		t.Fatal(err)
	}
	after, err = pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Items[0].PhotoURLs) != 1 {
		t.Fatal("empty additions discarded existing evidence")
	}
	remove = []string{"/synthetic/photo-c.jpg"}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, item.ID, domain.InspectionItemPatch{RemovePhotoURLs: &remove}); err != nil {
		t.Fatal(err)
	}
	after, err = pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Items[0].PhotoURLs) != 0 {
		t.Fatal("explicit removal did not clear last photo")
	}
	if err := pg.UpdateInspectionItem(ctx, ins.ID, "00000000-0000-0000-0000-000000000000", domain.InspectionItemPatch{PhotoURLs: &a}); err == nil {
		t.Fatal("unknown inspection item accepted")
	}
}
func TestLiveChecklistConcurrentVersionAllocation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	lock, err := pg.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	if _, err = lock.Exec(ctx, `LOCK TABLE checklist_templates IN SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	const n = 4
	results := make(chan error, n)
	versions := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			clone, e := pg.CloneChecklist(ctx, tpl.ID, "new_version", "", "", "review-fixture")
			if e == nil {
				versions <- clone.Version
			}
			results <- e
		}()
	}
	ready := false
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		var waiting int
		err := pg.Pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND (query LIKE '%INSERT INTO checklist_templates%' OR query LIKE '%pg_advisory_xact_lock(7042010%')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == n {
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err = lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(results)
	close(versions)
	if !ready {
		t.Fatal("concurrency fixture did not reach insert barrier")
	}
	successes, duplicates := 0, 0
	for e := range results {
		if e == nil {
			successes++
		} else if strings.Contains(e.Error(), "23505") {
			duplicates++
		} else {
			t.Errorf("unexpected clone error: %v", e)
		}
	}
	if successes != n {
		t.Fatalf("expected 4 distinct versions, successes=%d unique-key failures=%d", successes, duplicates)
	}
	var allocated []int
	for version := range versions {
		allocated = append(allocated, version)
	}
	sort.Ints(allocated)
	for i, version := range allocated {
		if version != i+2 {
			t.Fatalf("version allocation: %v", allocated)
		}
	}
}
func TestLiveChecklistApprovalRejectsUnknownID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	defer pg.Close()
	if err := pg.ApproveChecklist(ctx, "00000000-0000-0000-0000-000000000000", "review-fixture"); !errors.Is(err, ErrChecklistNotFound) {
		t.Fatalf("expected not-found approval error, got %v", err)
	}
}
func TestLiveChecklistApprovalPreservesArchivedState(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if err := pg.ApproveChecklist(ctx, tpl.ID, "review-fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SetChecklistArchive(ctx, tpl.ID, true); err != nil {
		t.Fatal(err)
	}
	err := pg.ApproveChecklist(ctx, tpl.ID, "late-reviewer")
	after, getErr := pg.GetChecklist(ctx, tpl.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if !errors.Is(err, ErrChecklistNotDraft) || after.Status != "archived" || after.ApprovedBy == nil || *after.ApprovedBy != "review-fixture" {
		t.Fatalf("late approval changed archive or reviewer: status=%s error=%v", after.Status, err)
	}
}

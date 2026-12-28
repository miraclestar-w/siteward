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

func TestLiveSpecialistDraftBlocksUnresolvedCriteria(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	tpl.Items[0].RequireCriteria = true
	for _, criteria := range []string{"符合【待填 业务条款】", "   "} {
		tpl.Items[0].PassCriteria = criteria
		if _, err := pg.UpdateChecklistDraft(ctx, tpl.ID, tpl); err != nil {
			t.Fatal(err)
		}
		if err := pg.ApproveChecklist(ctx, tpl.ID, "reviewer"); !errors.Is(err, domain.ErrChecklistIncomplete) {
			t.Fatalf("unresolved criteria were accepted: %v", err)
		}
		stored, err := pg.GetChecklist(ctx, tpl.ID)
		if err != nil || stored.Status != "draft" || stored.ApprovedAt != nil {
			t.Fatalf("failed review must keep a draft: %v", err)
		}
	}
	tpl.Items[0].PassCriteria = "演练窗口内存量测试会话不得断开"
	if _, err := pg.UpdateChecklistDraft(ctx, tpl.ID, tpl); err != nil {
		t.Fatal(err)
	}
	if err := pg.ApproveChecklist(ctx, tpl.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
}

func TestLiveEmptyInspectionExcludesLegacyFullScore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if err := pg.ApproveChecklist(ctx, tpl.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	var room string
	if err := pg.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE type='room' LIMIT 1`).Scan(&room); err != nil {
		t.Fatal(err)
	}
	ins := &domain.Inspection{LocationID: room, TemplateID: tpl.ID, Inspector: "fixture"}
	if err := pg.CreateInspection(ctx, ins); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := pg.Pool.Exec(cleanup, `DELETE FROM inspections WHERE id=$1`, ins.ID); err != nil {
			t.Error(err)
		}
	})
	detail, err := pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil || len(detail.Items) != 1 {
		t.Fatalf("expected a single item: %v", err)
	}
	na := "na"
	if err := pg.UpdateInspectionItem(ctx, ins.ID, detail.Items[0].ID, domain.InspectionItemPatch{Result: &na}); err != nil {
		t.Fatal(err)
	}
	score, rects, err := pg.CompleteInspection(ctx, ins.ID, "fixture", "")
	if err != nil || score.ScorePct != nil || score.ApplicableCount != 0 || rects != 0 {
		t.Fatalf("invalid completion: %+v %d %v", score, rects, err)
	}
	tag, err := pg.Pool.Exec(ctx, `UPDATE inspections SET score_pct=100 WHERE id=$1 AND score_pct IS NULL`, ins.ID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("all-NA archive must have NULL score: %v", err)
	}
	detail, err = pg.GetInspectionDetail(ctx, ins.ID)
	if err != nil || detail.ScorePct != nil || detail.Status != "completed" {
		t.Fatalf("expected a completed ungraded legacy record: %v", err)
	}
	list, err := pg.ListInspections(ctx, room, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list {
		if item.ID == ins.ID {
			if item.ScorePct != nil {
				t.Fatal("legacy score incorrectly included in list")
			}
			return
		}
	}
	t.Fatal("missing completed record")
}

func TestLiveCityTrendIncludesSecondaryRoomAndUsesLocalDate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	if err := pg.ApproveChecklist(ctx, tpl.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	city := "Analytics-" + tpl.Code
	var cityID, siteID, first, second string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,$1,'city') RETURNING id::text`, city).Scan(&cityID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pg.Pool.Exec(context.Background(), `DELETE FROM locations WHERE id=$1`, cityID); err != nil {
			t.Error(err)
		}
	})
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type,parent_id) VALUES($1,$1,'site',$2) RETURNING id::text`, "S-"+tpl.Code, cityID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	for i, id := range []*string{&first, &second} {
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type,parent_id) VALUES($1,$1,'room',$2) RETURNING id::text`, fmt.Sprintf("R%d-%s", i, tpl.Code), siteID).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	if first > second {
		first, second = second, first
	}
	ins := &domain.Inspection{LocationID: second, TemplateID: tpl.ID, Inspector: "fixture"}
	if err := pg.CreateInspection(ctx, ins); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pg.Pool.Exec(context.Background(), `DELETE FROM inspections WHERE id=$1`, ins.ID); err != nil {
			t.Error(err)
		}
	})
	now := time.Now().In(ShanghaiLoc)
	at := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 5, 0, 0, ShanghaiLoc)
	if _, err := pg.Pool.Exec(ctx, `UPDATE inspection_items SET result='fail' WHERE inspection_id=$1`, ins.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE inspections SET status='completed',completed_at=$2,score_pct=0 WHERE id=$1`, ins.ID, at); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scope *domain.ScopeFilter
		want  int
	}{
		{nil, 1},
		{&domain.ScopeFilter{Restricted: true, Locations: map[string]bool{second: true}}, 1},
		{&domain.ScopeFilter{Restricted: true, Locations: map[string]bool{first: true}}, 0},
		{&domain.ScopeFilter{Restricted: true, Locations: map[string]bool{second: true}, VendorID: "fixture"}, 0},
	} {
		stats, err := pg.GetGovernanceAnalytics(ctx, false, tc.scope, city, 7)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, pt := range stats.Trend {
			count += pt.SampleCount
			if pt.SampleCount > 0 && (pt.Date != at.Format("2006-01-02") || pt.CompliancePct == nil || *pt.CompliancePct != 0) {
				t.Fatalf("wrong local day or score: %+v", pt)
			}
		}
		if count != tc.want || len(stats.Annotations) != tc.want {
			t.Fatalf("scope %+v: got %d samples and %d events, want %d", tc.scope, count, len(stats.Annotations), tc.want)
		}
	}
}

func TestLiveInspectionScoresAndRectifications(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pg := openLiveTestPG(t, ctx)
	t.Cleanup(pg.Close)
	tpl := newChecklistRegressionTemplate(t, pg, ctx)
	for _, key := range []string{"02", "03", "04"} {
		tpl.Items = append(tpl.Items, domain.ChecklistItemSpec{Key: key, Title: "Score fixture " + key})
	}
	if _, err := pg.UpdateChecklistDraft(ctx, tpl.ID, tpl); err != nil {
		t.Fatal(err)
	}
	if err := pg.ApproveChecklist(ctx, tpl.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	var roomID string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations(code,name,type) VALUES($1,'Score test','room') RETURNING id::text`, tpl.Code).Scan(&roomID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{"DELETE FROM rectifications WHERE location_id=$1", "DELETE FROM inspections WHERE location_id=$1", "DELETE FROM locations WHERE id=$1"} {
			if _, err := pg.Pool.Exec(context.Background(), query, roomID); err != nil {
				t.Error(err)
			}
		}
	})
	for _, tc := range []struct {
		results              []string
		score                float64
		applicable, failures int
	}{
		{[]string{"fail", "fail", "fail", "fail"}, 0, 4, 4},
		{[]string{"pass", "pass", "fail", "na"}, 66.7, 3, 1},
	} {
		ins := &domain.Inspection{LocationID: roomID, TemplateID: tpl.ID, InspectionType: "acceptance", Inspector: "fixture"}
		if err := pg.CreateInspection(ctx, ins); err != nil {
			t.Fatal(err)
		}
		detail, err := pg.GetInspectionDetail(ctx, ins.ID)
		if err != nil || len(detail.Items) != len(tc.results) {
			t.Fatalf("missing inspection items: %v", err)
		}
		for i, result := range tc.results {
			if err := pg.UpdateInspectionItem(ctx, ins.ID, detail.Items[i].ID, domain.InspectionItemPatch{Result: &result}); err != nil {
				t.Fatal(err)
			}
		}
		score, rects, err := pg.CompleteInspection(ctx, ins.ID, "fixture", "")
		if err != nil || score.Status() != "scored" || score.ApplicableCount != tc.applicable || score.ScorePct == nil || *score.ScorePct != tc.score || rects != tc.failures {
			t.Fatalf("results=%v score=%+v rects=%d err=%v", tc.results, score, rects, err)
		}
		if _, _, err := pg.CompleteInspection(ctx, ins.ID, "fixture", ""); err == nil {
			t.Fatal("completed inspection reopened")
		}
		stored, err := pg.GetInspectionDetail(ctx, ins.ID)
		if err != nil || stored.ScorePct == nil || *stored.ScorePct != tc.score || stored.FailCount != tc.failures {
			t.Fatalf("incorrect archive: %v", err)
		}
	}
	scope := &domain.ScopeFilter{Restricted: true, Locations: map[string]bool{roomID: true}}
	stats, err := pg.GetGovernanceAnalytics(ctx, false, scope, "all", 7)
	if err != nil {
		t.Fatal(err)
	}
	latest := stats.Trend[len(stats.Trend)-1]
	if latest.SampleCount != 2 || latest.CompliancePct == nil || *latest.CompliancePct != 33.4 || latest.OpenRectifications != 5 {
		t.Fatalf("expected a per-inspection mean with 5 failures: %+v", latest)
	}
}

package scheduler

import (
	"context"
	"dcim/internal/testpg"
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

type fakeLeader struct {
	leader bool
	nodeID string
}

func (f fakeLeader) IsLeader() bool { return f.leader }
func (f fakeLeader) NodeID() string { return f.nodeID }

func TestFollowerNeverExecutesScheduledTasks(t *testing.T) {
	eng := New(nil, nil, fakeLeader{leader: false, nodeID: "node-follower"}, Config{})
	esc, soon := eng.RunOverdueRectificationScan(context.Background())
	if esc != 0 || soon != 0 {
		t.Fatalf("follower must skip rectification scan, got esc=%d soon=%d", esc, soon)
	}
	checked, changed := eng.RunScheduledConfigBackup(context.Background())
	if checked != 0 || changed != 0 {
		t.Fatalf("follower must skip config backup, got checked=%d changed=%d", checked, changed)
	}
	eng.RunScaleMaintenance(context.Background())
	if st := eng.Stats(); st.RectScansTotal != 0 || st.ConfigBackupsTotal != 0 || st.MaintenanceRunsTotal != 0 {
		t.Fatalf("follower must record zero executions, got %+v", st)
	}
}

func TestShouldAutoBackupDeviceRules(t *testing.T) {
	// Opt-in device with own credentials
	u, p, ok := shouldAutoBackupDevice(domain.Device{
		MgmtIP: "10.0.1.5",
		ProtocolCfg: domain.JSONMap{
			"auto_backup":  true,
			"ssh_user":     "ro-admin",
			"ssh_password": "secret",
		},
	}, false, "", "")
	if !ok || u != "ro-admin" || p != "secret" {
		t.Fatalf("expected opt-in device allowed, got ok=%v u=%q", ok, u)
	}

	// Explicit opt-out overrides globalEnable=true
	_, _, ok = shouldAutoBackupDevice(domain.Device{
		MgmtIP: "10.0.1.6",
		ProtocolCfg: domain.JSONMap{
			"auto_backup": false,
		},
	}, true, "global-u", "global-p")
	if ok {
		t.Fatalf("explicit auto_backup=false must not be backed up even when globalEnable=true")
	}

	// Missing credentials must be skipped
	_, _, ok = shouldAutoBackupDevice(domain.Device{
		MgmtIP:      "10.0.1.7",
		ProtocolCfg: domain.JSONMap{"auto_backup": true},
	}, false, "", "")
	if ok {
		t.Fatalf("device without ssh credentials must be skipped")
	}
}

func TestLiveSchedulerOverdueRectificationEscalation(t *testing.T) {
	dsn := testpg.DSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pg, err := store.NewPGStore(ctx, dsn)
	if err != nil {
		t.Fatal("isolated PostgreSQL unavailable")
	}
	defer pg.Close()
	if err := pg.RunMigrations(ctx, "../../migrations", store.DefaultMigrationFiles); err != nil {
		t.Fatal(err)
	}
	var roomID string
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO locations (type,code,name) VALUES ('room',gen_random_uuid()::text,'scheduler fixture') RETURNING id::text`).Scan(&roomID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pg.Pool.Exec(context.Background(), `DELETE FROM locations WHERE id=$1`, roomID) }()
	code := "REC-SCHED-E2E-" + time.Now().Format("150405")
	policy, err := pg.GetEscalationPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().In(store.ShanghaiLoc).AddDate(0, 0, -policy.L2OverdueDays).Format("2006-01-02")
	var recID string
	err = pg.Pool.QueryRow(ctx, `
		INSERT INTO rectifications (code, location_id, title, risk_level, owner_name, due_date, status, escalated_to_hq, created_by)
		VALUES ($1,$2,'调度器逾期升级测试整改单','high','sched-owner',$3::date,'open',false,'test')
		RETURNING id::text`, code, roomID, yesterday).Scan(&recID)
	if err != nil {
		t.Fatalf("insert test rectification failed: %v", err)
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM events WHERE dedup_key LIKE $1`, "rect_overdue:"+code+"%")
		_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE entity_id = $1`, recID)
		_, _ = pg.Pool.Exec(cleanCtx, `DELETE FROM rectifications WHERE id = $1`, recID)
	}()

	eng := New(pg, store.NewLocalBus(), fakeLeader{leader: true, nodeID: "leader-1"}, Config{})
	escCount, _ := eng.RunOverdueRectificationScan(ctx)
	if escCount < 1 {
		t.Fatalf("expected >=1 escalated rectification, got %d", escCount)
	}

	var escalated bool
	if err := pg.Pool.QueryRow(ctx, `SELECT escalated_to_hq FROM rectifications WHERE id = $1`, recID).Scan(&escalated); err != nil || !escalated {
		t.Fatalf("expected escalated_to_hq=true after scan, got err=%v escalated=%v", err, escalated)
	}

	var evCnt int
	_ = pg.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE dedup_key LIKE $1`, "rect_overdue:"+code+"%").Scan(&evCnt)
	if evCnt != 1 {
		t.Fatalf("expected 1 deduplicated overdue event, got %d", evCnt)
	}

	// Second scan must be idempotent (must NOT escalate the same record again)
	esc2, _ := eng.RunOverdueRectificationScan(ctx)
	if esc2 != 0 {
		t.Fatalf("expected idempotent 0 escalations on second run, got %d", esc2)
	}
}

func TestBuildEscalationNotificationSilenceAware(t *testing.T) {
	items := []domain.RectificationEscalationItem{
		{
			RectificationID: "r1",
			Code:            "REC-001",
			LocationName:    "2F 汇聚机房",
			Title:           "UPS 电池内阻偏高",
			OwnerName:       "王工",
			DueDate:         "2026-12-10",
			OverdueDays:     13,
			Tier:            "L2_escalate",
		},
		{
			RectificationID: "r2",
			Code:            "REC-002",
			LocationName:    "3F 配线间",
			Title:           "漏水绳未复归",
			OwnerName:       "李工",
			DueDate:         "2026-12-19",
			OverdueDays:     4,
			Tier:            "L1_remind",
		},
		{
			RectificationID: "r3",
			Code:            "REC-003",
			LocationName:    "4F 弱电井",
			Title:           "割接期间维护整改",
			OwnerName:       "赵工",
			DueDate:         "2026-12-18",
			OverdueDays:     5,
			Tier:            "silenced",
			SilenceTitle:    "周末割接静默窗",
		},
	}
	summary := domain.GovernanceEscalationSummary{PolicyEnabled: true, L1OverdueDays: 3, L2OverdueDays: 7, SilencedCount: 1}
	title, body, ok := buildEscalationNotification(nil, nil, items, summary)
	if !ok {
		t.Fatalf("expected shouldNotify=true")
	}
	if !strings.Contains(title, "L2:1 / L1:1") {
		t.Fatalf("unexpected title: %s", title)
	}
	if !strings.Contains(body, "REC-001") || !strings.Contains(body, "REC-002") {
		t.Fatalf("expected L2 and L1 items in body: %s", body)
	}
	if strings.Contains(body, "REC-003") {
		t.Fatalf("silenced item must not appear as active alert: %s", body)
	}
	if !strings.Contains(body, "维护静默窗口") {
		t.Fatalf("expected silence note in body: %s", body)
	}

	// All silenced -> no notification
	_, _, okSilenced := buildEscalationNotification(nil, nil, items[2:3], summary)
	if okSilenced {
		t.Fatalf("all-silenced items must suppress webhook notification")
	}
}

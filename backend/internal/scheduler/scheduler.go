package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dcim/internal/domain"
	"dcim/internal/poller"
	"dcim/internal/store"
)

// LeaderChecker abstracts HA leader lease status so scheduler can be tested cleanly without full cluster setup.
type LeaderChecker interface {
	IsLeader() bool
	NodeID() string
}

type Config struct {
	RectificationInterval time.Duration // Default: 30m
	ConfigBackupInterval  time.Duration // Default: 6h
	MaintenanceInterval   time.Duration // Default: 6h
	EnableGlobalAutoSSH   bool          // If true, backs up any device with SSH credentials; otherwise only devices with protocol_cfg.auto_backup=true
	DefaultSSHUser        string
	DefaultSSHPass        string
}

type Stats struct {
	RectScansTotal        int64 `json:"rect_scans_total"`
	RectEscalatedTotal    int64 `json:"rect_escalated_total"`
	ConfigBackupsTotal    int64 `json:"config_backups_total"`
	ConfigChangesDetected int64 `json:"config_changes_detected"`
	MaintenanceRunsTotal  int64 `json:"maintenance_runs_total"`
}

// Engine executes periodic background governance, read-only config baseline, and PG partition maintenance jobs
// strictly on the elected HA Leader node.
type Engine struct {
	pg     *store.PGStore
	bus    *store.Bus
	leader LeaderChecker
	cfg    Config

	rectScans       atomic.Int64
	rectEscalated   atomic.Int64
	configBackups   atomic.Int64
	configChanges   atomic.Int64
	maintenanceRuns atomic.Int64
}

func New(pg *store.PGStore, bus *store.Bus, leader LeaderChecker, cfg Config) *Engine {
	if cfg.RectificationInterval <= 0 {
		cfg.RectificationInterval = 30 * time.Minute
	}
	if cfg.ConfigBackupInterval <= 0 {
		cfg.ConfigBackupInterval = 6 * time.Hour
	}
	if cfg.MaintenanceInterval <= 0 {
		cfg.MaintenanceInterval = 6 * time.Hour
	}
	if cfg.DefaultSSHUser == "" {
		cfg.DefaultSSHUser = strings.TrimSpace(os.Getenv("DEVICE_SSH_USER"))
	}
	if cfg.DefaultSSHPass == "" {
		cfg.DefaultSSHPass = os.Getenv("DEVICE_SSH_PASS")
	}
	return &Engine{
		pg:     pg,
		bus:    bus,
		leader: leader,
		cfg:    cfg,
	}
}

func (e *Engine) Stats() Stats {
	return Stats{
		RectScansTotal:        e.rectScans.Load(),
		RectEscalatedTotal:    e.rectEscalated.Load(),
		ConfigBackupsTotal:    e.configBackups.Load(),
		ConfigChangesDetected: e.configChanges.Load(),
		MaintenanceRunsTotal:  e.maintenanceRuns.Load(),
	}
}

func (e *Engine) isLeader() bool {
	return e.leader == nil || e.leader.IsLeader()
}

func (e *Engine) nodeID() string {
	if e.leader == nil {
		return "standalone"
	}
	return e.leader.NodeID()
}

// Start runs all scheduled background loops until ctx is canceled.
func (e *Engine) Start(ctx context.Context) {
	rectTicker := time.NewTicker(e.cfg.RectificationInterval)
	cfgTicker := time.NewTicker(e.cfg.ConfigBackupInterval)
	maintTicker := time.NewTicker(e.cfg.MaintenanceInterval)
	defer rectTicker.Stop()
	defer cfgTicker.Stop()
	defer maintTicker.Stop()

	// Delay initial overdue scan slightly so HA leader election finishes first
	select {
	case <-ctx.Done():
		return
	case <-time.After(15 * time.Second):
		e.RunOverdueRectificationScan(ctx)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-rectTicker.C:
			e.RunOverdueRectificationScan(ctx)
		case <-cfgTicker.C:
			e.RunScheduledConfigBackup(ctx)
		case <-maintTicker.C:
			e.RunScaleMaintenance(ctx)
		}
	}
}

// RunOverdueRectificationScan escalates overdue rectifications on Leader using silence-aware
// L1/L2 escalation tiers, emits deduplicated events, and dispatches a structured DingTalk summary.
func (e *Engine) RunOverdueRectificationScan(ctx context.Context) (int, int) {
	if !e.isLeader() || e.pg == nil {
		return 0, 0
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	e.rectScans.Add(1)
	escalated, dueSoon, err := e.pg.ScanAndEscalateOverdueRectifications(runCtx)
	if err != nil {
		slog.Error("overdue rectification scan failed", "component", "scheduler", "error", err)
		return 0, 0
	}

	// Evaluate silence-aware L1/L2 escalation tiers across all open rectifications
	tierItems, tierSummary, tierErr := e.pg.EvaluateRectificationEscalations(runCtx, nil)
	if tierErr != nil {
		slog.Warn("tiered escalation evaluation failed, falling back to base scan", "component", "scheduler", "error", tierErr)
	}
	tierByID := make(map[string]domain.RectificationEscalationItem, len(tierItems))
	for _, ti := range tierItems {
		tierByID[ti.RectificationID] = ti
	}

	// Emit events for newly escalated items (skipping items actively silenced by a maintenance window)
	dispatched := 0
	for _, r := range escalated {
		if ti, ok := tierByID[r.ID]; ok && ti.Tier == "silenced" {
			slog.Info("skipping overdue rectification alert during maintenance silence",
				"component", "scheduler", "code", r.Code, "silence", ti.SilenceTitle)
			continue
		}
		dispatched++
		locID := r.LocationID
		sev := "warning"
		if r.RiskLevel == "critical" || r.RiskLevel == "high" {
			sev = "critical"
		}
		tierTag := "overdue"
		if ti, ok := tierByID[r.ID]; ok && ti.Tier != "" {
			tierTag = ti.Tier
		}
		ev := &domain.Event{
			OccurredAt: time.Now(),
			LocationID: &locID,
			EventType:  "rectification_overdue",
			Severity:   sev,
			Source:     "scheduler",
			Summary:    fmt.Sprintf("整改单 %s（%s）已超期（截止 %s），已自动升级本部督办：%s", r.Code, r.LocationName, r.DueDate, r.Title),
			Detail: domain.JSONMap{
				"rectification_id": r.ID,
				"code":             r.Code,
				"due_date":         r.DueDate,
				"owner_name":       r.OwnerName,
				"risk_level":       r.RiskLevel,
				"escalation_tier":  tierTag,
			},
			DedupKey: fmt.Sprintf("rect_overdue:%s:%s", r.Code, tierTag),
		}
		if err := e.pg.IngestEventWithEngine(runCtx, ev); err == nil && e.bus != nil {
			_ = e.bus.Publish("dcim.events.governance", store.BusMessage{
				Type:    "event",
				NodeID:  e.nodeID(),
				Payload: ev,
			})
		}
	}

	if dispatched > 0 {
		e.rectEscalated.Add(int64(dispatched))
	}

	title, body, shouldNotify := buildEscalationNotification(escalated, dueSoon, tierItems, tierSummary)
	if !shouldNotify {
		return dispatched, len(dueSoon)
	}
	severity := "warning"
	if tierSummary.L2EscalateCount > 0 || strings.Contains(body, "[L2 抄送本部]") {
		severity = "critical"
	}
	if rep, err := e.pg.DispatchAlertNotification(runCtx, title, body, severity, ""); err != nil {
		// Silently skip when no notification channel is enabled; log real dispatch failures
		if !errors.Is(err, store.ErrNoNotificationChannelEnabled) && !strings.Contains(err.Error(), "未启用") {
			slog.Warn("escalation webhook notification failed", "component", "scheduler", "error", err)
		}
	} else if rep != nil && rep.TotalSent > 0 {
		slog.Info("escalation webhook notification dispatched",
			"component", "scheduler", "channels_sent", rep.TotalSent, "severity", severity)
	}
	return dispatched, len(dueSoon)
}

// buildEscalationNotification formats a silence-aware tiered L1/L2 Markdown digest for webhook dispatch.
func buildEscalationNotification(
	escalated []domain.Rectification,
	dueSoon []domain.Rectification,
	tierItems []domain.RectificationEscalationItem,
	summary domain.GovernanceEscalationSummary,
) (title string, body string, shouldNotify bool) {
	var l2Lines, l1Lines []string
	silencedCount := 0

	if len(tierItems) > 0 && summary.PolicyEnabled {
		for _, item := range tierItems {
			switch item.Tier {
			case "L2_escalate":
				l2Lines = append(l2Lines, fmt.Sprintf("- **[L2 抄送本部]** `%s` | %s | 逾期 %d 天（截止 `%s`）| %s（责任人：%s）",
					item.Code, item.LocationName, item.OverdueDays, item.DueDate, item.Title, item.OwnerName))
			case "L1_remind":
				l1Lines = append(l1Lines, fmt.Sprintf("- **[L1 催办]** `%s` | %s | 逾期 %d 天（截止 `%s`）| %s（责任人：%s）",
					item.Code, item.LocationName, item.OverdueDays, item.DueDate, item.Title, item.OwnerName))
			case "silenced":
				silencedCount++
			}
		}
	} else {
		for _, r := range escalated {
			l1Lines = append(l1Lines, fmt.Sprintf("- **%s** | %s | 截止 `%s` | %s（责任人：%s）",
				r.Code, r.LocationName, r.DueDate, r.Title, r.OwnerName))
		}
	}

	if len(l2Lines) == 0 && len(l1Lines) == 0 {
		return "", "", false
	}

	var sections []string
	if len(l2Lines) > 0 {
		sections = append(sections, fmt.Sprintf("### L2 严重超期升级（%d 项）\n%s", len(l2Lines), strings.Join(l2Lines, "\n")))
	}
	if len(l1Lines) > 0 {
		sections = append(sections, fmt.Sprintf("### L1 逾期催办（%d 项）\n%s", len(l1Lines), strings.Join(l1Lines, "\n")))
	}
	if silencedCount > 0 {
		sections = append(sections, fmt.Sprintf("> 另有 **%d** 项逾期整改单处于维护静默窗口内，本次已自动跳过告警。", silencedCount))
	}
	if len(dueSoon) > 0 {
		sections = append(sections, fmt.Sprintf("> 另有 **%d** 项整改单将在 48 小时内到期，请提前跟进。", len(dueSoon)))
	}

	title = fmt.Sprintf("SiteWard 整改分级督办（L2:%d / L1:%d）", len(l2Lines), len(l1Lines))
	return title, strings.Join(sections, "\n\n"), true
}

func shouldAutoBackupDevice(d domain.Device, globalEnable bool, defaultUser, defaultPass string) (string, string, bool) {
	if strings.TrimSpace(d.MgmtIP) == "" {
		return "", "", false
	}
	autoFlag := globalEnable
	sshUser := defaultUser
	sshPass := defaultPass
	if d.ProtocolCfg != nil {
		if v, ok := d.ProtocolCfg["auto_backup"].(bool); ok {
			autoFlag = v
		}
		if u, ok := d.ProtocolCfg["ssh_user"].(string); ok && strings.TrimSpace(u) != "" {
			sshUser = strings.TrimSpace(u)
		}
		if p, ok := d.ProtocolCfg["ssh_password"].(string); ok && p != "" {
			sshPass = p
		}
	}
	if !autoFlag || sshUser == "" || sshPass == "" {
		return "", "", false
	}
	return sshUser, sshPass, true
}

// RunScheduledConfigBackup pulls strictly read-only running configs for opt-in devices on Leader
// and records a `config_changed` audit event whenever a checksum diff is detected.
func (e *Engine) RunScheduledConfigBackup(ctx context.Context) (checked int, changed int) {
	if !e.isLeader() || e.pg == nil {
		return 0, 0
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	devs, err := e.pg.ListDevicesRawForPoller(runCtx)
	if err != nil || len(devs) == 0 {
		return 0, 0
	}

	type job struct {
		dev  domain.Device
		user string
		pass string
	}
	jobs := make(chan job, len(devs))
	for _, d := range devs {
		if u, p, ok := shouldAutoBackupDevice(d, e.cfg.EnableGlobalAutoSSH, e.cfg.DefaultSSHUser, e.cfg.DefaultSSHPass); ok {
			jobs <- job{dev: d, user: u, pass: p}
		}
	}
	close(jobs)
	if len(jobs) == 0 {
		return 0, 0
	}

	var (
		wg         sync.WaitGroup
		checkedCnt atomic.Int32
		changedCnt atomic.Int32
	)
	workers := 4
	if len(jobs) < workers {
		workers = len(jobs)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if runCtx.Err() != nil {
					return
				}
				checkedCnt.Add(1)
				e.configBackups.Add(1)
				snap, didChange, fetchErr := poller.FetchReadOnlyConfigSnapshot(runCtx, e.pg, j.dev, j.user, j.pass)
				if fetchErr != nil {
					slog.Warn("scheduled config backup failed", "component", "scheduler", "device", j.dev.Name, "error", fetchErr)
					continue
				}
				if didChange && snap != nil {
					changedCnt.Add(1)
					e.configChanges.Add(1)
					devID := j.dev.ID
					roomID := j.dev.RoomID
					ev := &domain.Event{
						OccurredAt: time.Now(),
						LocationID: &roomID,
						DeviceID:   &devID,
						DeviceName: j.dev.Name,
						EventType:  "config_changed",
						Severity:   "info",
						Source:     "scheduler_ssh_ro",
						Summary:    fmt.Sprintf("设备 %s 运行配置发生变更（%s，版本 %s）", j.dev.Name, snap.DiffSummary, snap.VersionRef),
						Detail: domain.JSONMap{
							"version_ref":  snap.VersionRef,
							"checksum":     snap.Checksum,
							"diff_summary": snap.DiffSummary,
						},
					}
					if err := e.pg.IngestEventWithEngine(runCtx, ev); err == nil && e.bus != nil {
						_ = e.bus.Publish("dcim.events.config", store.BusMessage{
							Type:    "event",
							NodeID:  e.nodeID(),
							Payload: ev,
						})
					}
				}
			}
		}()
	}
	wg.Wait()
	return int(checkedCnt.Load()), int(changedCnt.Load())
}

// RunScaleMaintenance ensures future monthly partitions exist and rotates aged resolved events/audit logs.
func (e *Engine) RunScaleMaintenance(ctx context.Context) {
	if !e.isLeader() || e.pg == nil {
		return
	}
	mCtx, mCancel := context.WithTimeout(ctx, 30*time.Second)
	defer mCancel()
	e.maintenanceRuns.Add(1)
	evArch, auArch, maintErr := e.pg.RunScaleMaintenance(mCtx)
	if maintErr != nil {
		slog.Warn("periodic scale maintenance warning", "component", "scheduler", "error", maintErr)
	} else if evArch > 0 || auArch > 0 {
		slog.Info("periodic scale maintenance archived records", "component", "scheduler", "events_archived", evArch, "audit_logs_archived", auArch)
	}
	// Automated local / off-site S3 backup archiving if BACKUP_AUTO_DIR or BACKUP_S3_* is configured and due
	autoDir := strings.TrimSpace(os.Getenv("BACKUP_AUTO_DIR"))
	if autoDir != "" || store.LoadBackupS3ConfigFromEnv().Enabled() {
		bh := e.pg.GetBackupHealth(mCtx)
		due := bh.LastBackupAt == nil || time.Since(*bh.LastBackupAt) >= time.Duration(bh.AutoBackupIntervalHours)*time.Hour
		if due {
			if run, bErr := e.pg.WriteScheduledLocalBackup(mCtx, autoDir, "scheduler", false); bErr != nil {
				slog.Warn("scheduled backup failed", "component", "scheduler", "error", bErr)
			} else if run != nil {
				slog.Info("scheduled backup archived", "component", "scheduler", "mode", run.Mode, "file", run.FilePath, "encrypted", run.Encrypted, "bytes", run.SizeBytes)
			}
		}
	}
}

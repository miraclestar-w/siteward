package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"dcim/internal/domain"
)

// ShanghaiLoc guarantees consistent business day/month cutoffs independent of DB/OS timezone.
var ShanghaiLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// ShanghaiDayBounds returns strict half-open [start, end) bounds for a YYYY-MM-DD day in Asia/Shanghai.
func ShanghaiDayBounds(dateStr string) (time.Time, time.Time) {
	now := time.Now().In(ShanghaiLoc)
	if dateStr != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", dateStr, ShanghaiLoc); err == nil {
			now = parsed
		}
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ShanghaiLoc)
	return start, start.AddDate(0, 0, 1)
}

// ShanghaiMonthBounds returns strict half-open [start, end) bounds for YYYY-MM in Asia/Shanghai.
func ShanghaiMonthBounds(monthStr string) (time.Time, time.Time, string) {
	now := time.Now().In(ShanghaiLoc)
	if monthStr != "" {
		if parsed, err := time.ParseInLocation("2006-01", monthStr, ShanghaiLoc); err == nil {
			now = parsed
		}
	}
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, ShanghaiLoc)
	return start, start.AddDate(0, 1, 0), start.Format("2006-01")
}

// Calculate95thPeak mirrors dcim-v3 billing math: sort descending, drop top floor(n * 0.05) samples.
func Calculate95thPeak(samplesMbps []float64) (rawPeak, peak95 float64) {
	if len(samplesMbps) == 0 {
		return 0, 0
	}
	sorted := make([]float64, len(samplesMbps))
	copy(sorted, samplesMbps)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] > sorted[j] })
	rawPeak = sorted[0]
	remove := int(float64(len(sorted)) * 0.05)
	if remove >= len(sorted) {
		remove = len(sorted) - 1
	}
	peak95 = math.Round(sorted[remove]*10) / 10
	rawPeak = math.Round(rawPeak*10) / 10
	return rawPeak, peak95
}

// --- User Notification Phone & DingTalk Webhook Engine ---

func (s *PGStore) UpdateUserProfile(ctx context.Context, userID, displayName, notifyPhone string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE users
		SET display_name = COALESCE(NULLIF($2,''), display_name),
		    notify_phone = $3
		WHERE id = $1`, userID, strings.TrimSpace(displayName), strings.TrimSpace(notifyPhone))
	return err
}

func (s *PGStore) GetAlertRulesConfig(ctx context.Context) (*domain.AlertRulesConfig, error) {
	var cfg domain.AlertRulesConfig
	err := s.Pool.QueryRow(ctx, `
		SELECT id, dingtalk_webhook, dingtalk_enabled, throttle_minutes, notify_on_recover, updated_by, updated_at
		FROM alert_rules_config WHERE id = 'default'`).Scan(
		&cfg.ID, &cfg.DingTalkWebhook, &cfg.DingTalkEnabled, &cfg.ThrottleMinutes, &cfg.NotifyOnRecover, &cfg.UpdatedBy, &cfg.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *PGStore) SaveAlertRulesConfig(ctx context.Context, cfg *domain.AlertRulesConfig) error {
	if cfg.ThrottleMinutes <= 0 {
		cfg.ThrottleMinutes = 15
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO alert_rules_config (id, dingtalk_webhook, dingtalk_enabled, throttle_minutes, notify_on_recover, updated_by, updated_at)
		VALUES ('default', $1, $2, $3, $4, $5, now())
		ON CONFLICT (id) DO UPDATE SET
			dingtalk_webhook = EXCLUDED.dingtalk_webhook,
			dingtalk_enabled = EXCLUDED.dingtalk_enabled,
			throttle_minutes = EXCLUDED.throttle_minutes,
			notify_on_recover = EXCLUDED.notify_on_recover,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()`,
		strings.TrimSpace(cfg.DingTalkWebhook), cfg.DingTalkEnabled, cfg.ThrottleMinutes, cfg.NotifyOnRecover, cfg.UpdatedBy)
	return err
}

func BuildDingTalkMarkdownPayload(title, body string, atPhones []string) []byte {
	var clean []string
	for _, p := range atPhones {
		p = strings.TrimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	atLine := ""
	if len(clean) > 0 {
		atLine = "\n\n@" + strings.Join(clean, " @")
	}
	b, _ := json.Marshal(map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": title,
			"text":  "### " + title + "\n\n" + body + atLine,
		},
		"at": map[string]any{
			"atMobiles": clean,
			"isAtAll":   false,
		},
	})
	return b
}

func (s *PGStore) SendDingTalkTest(ctx context.Context, title, body string) error {
	cfg, err := s.GetAlertRulesConfig(ctx)
	if err != nil {
		return err
	}
	if !cfg.DingTalkEnabled || cfg.DingTalkWebhook == "" {
		return fmt.Errorf("钉钉通知未启用或 Webhook 为空")
	}
	rows, _ := s.Pool.Query(ctx, `SELECT notify_phone FROM users WHERE is_active = true AND notify_phone <> ''`)
	var phones []string
	if rows != nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				phones = append(phones, p)
			}
		}
		rows.Close()
	}
	payload := BuildDingTalkMarkdownPayload(title, body, phones)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.DingTalkWebhook, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("dingtalk webhook HTTP %d", resp.StatusCode)
	}
	return nil
}

// --- ISP on_anomaly Ingestion & Query ---

// EvaluateISPAnomaly triggers raw second-level sample retention only on packet loss, high latency (>=100ms), or high jitter (>=20ms).
func EvaluateISPAnomaly(avgLatencyMs, jitterStdMs, lossPct float64) bool {
	return lossPct > 0 || avgLatencyMs >= 100.0 || jitterStdMs >= 20.0
}

func (s *PGStore) IngestISPMinute(ctx context.Context, locationID string, circuitID *string, target string, bucket time.Time, avgMs, maxMs, jitterMs, lossPct float64, rawSamples []any) (*domain.ISPMinuteSummary, error) {
	isAnomaly := EvaluateISPAnomaly(avgMs, jitterMs, lossPct)
	var rawJSON []byte = []byte("[]")
	if isAnomaly && len(rawSamples) > 0 {
		rawJSON, _ = json.Marshal(rawSamples)
	}
	var out domain.ISPMinuteSummary
	var storedRaw []byte
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO isp_minute_summaries (location_id, circuit_id, target, bucket_minute, avg_latency_ms, max_latency_ms, jitter_std_ms, loss_pct, is_anomaly, raw_samples)
		VALUES ($1,$2,$3,date_trunc('minute',$4::timestamptz),$5,$6,$7,$8,$9,$10::jsonb)
		ON CONFLICT (location_id, target, bucket_minute) DO UPDATE SET
			avg_latency_ms = EXCLUDED.avg_latency_ms,
			max_latency_ms = GREATEST(isp_minute_summaries.max_latency_ms, EXCLUDED.max_latency_ms),
			jitter_std_ms = EXCLUDED.jitter_std_ms,
			loss_pct = EXCLUDED.loss_pct,
			is_anomaly = isp_minute_summaries.is_anomaly OR EXCLUDED.is_anomaly,
			raw_samples = CASE WHEN EXCLUDED.is_anomaly THEN EXCLUDED.raw_samples ELSE isp_minute_summaries.raw_samples END
		RETURNING id, location_id, circuit_id, target, bucket_minute, avg_latency_ms, max_latency_ms, jitter_std_ms, loss_pct, is_anomaly, raw_samples`,
		locationID, circuitID, target, bucket, avgMs, maxMs, jitterMs, lossPct, isAnomaly, rawJSON).Scan(
		&out.ID, &out.LocationID, &out.CircuitID, &out.Target, &out.BucketMinute,
		&out.AvgLatencyMs, &out.MaxLatencyMs, &out.JitterStdMs, &out.LossPct, &out.IsAnomaly, &storedRaw)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(storedRaw, &out.RawSamples)
	return &out, nil
}

func (s *PGStore) ListISPMinuteSummaries(ctx context.Context, limit int) ([]domain.ISPMinuteSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT m.id, m.location_id, l.name, m.circuit_id, m.target, m.bucket_minute,
		       m.avg_latency_ms, m.max_latency_ms, m.jitter_std_ms, m.loss_pct, m.is_anomaly, m.raw_samples
		FROM isp_minute_summaries m
		JOIN locations l ON l.id = m.location_id
		ORDER BY m.bucket_minute DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ISPMinuteSummary
	for rows.Next() {
		var m domain.ISPMinuteSummary
		var raw []byte
		if err := rows.Scan(&m.ID, &m.LocationID, &m.LocationName, &m.CircuitID, &m.Target, &m.BucketMinute,
			&m.AvgLatencyMs, &m.MaxLatencyMs, &m.JitterStdMs, &m.LossPct, &m.IsAnomaly, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &m.RawSamples)
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- 95th Percentile Billing Reports ---

func (s *PGStore) ListCircuitPeak95(ctx context.Context, month string) ([]domain.CircuitPeak95Report, error) {
	_, _, m := ShanghaiMonthBounds(month)
	rows, err := s.Pool.Query(ctx, `
		SELECT p.id, p.circuit_id, c.circuit_code, c.carrier, l.name, p.month,
		       p.raw_peak_mbps, p.peak95_mbps, p.committed_mbps, p.utilization_pct, p.sample_count, p.calculated_at
		FROM circuit_peak95_reports p
		JOIN circuits c ON c.id = p.circuit_id
		JOIN locations l ON l.id = c.location_id
		WHERE p.month = $1
		ORDER BY p.utilization_pct DESC, c.circuit_code`, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.CircuitPeak95Report
	for rows.Next() {
		var r domain.CircuitPeak95Report
		if err := rows.Scan(&r.ID, &r.CircuitID, &r.CircuitCode, &r.Carrier, &r.LocationName, &r.Month,
			&r.RawPeakMbps, &r.Peak95Mbps, &r.CommittedMbps, &r.UtilizationPct, &r.SampleCount, &r.CalculatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Sync Jobs (success / partial / failed + Watermark Protection) ---

// RecordSyncJobRun guarantees partial/failed sync runs NEVER overwrite a healthy last_success_watermark.
func (s *PGStore) RecordSyncJobRun(ctx context.Context, jobKey, source, status string, okCnt, failCnt int, message string) (*domain.SyncJobRun, error) {
	if status != "success" && status != "partial" && status != "failed" {
		status = "failed"
	}
	var prevWatermark *time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT last_success_watermark FROM sync_job_runs WHERE job_key = $1 AND last_success_watermark IS NOT NULL ORDER BY started_at DESC LIMIT 1`, jobKey).Scan(&prevWatermark)

	now := time.Now().In(ShanghaiLoc)
	nextWatermark := prevWatermark
	if status == "success" {
		nextWatermark = &now
	}

	var run domain.SyncJobRun
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO sync_job_runs (job_key, source, status, records_ok, records_failed, watermark_ts, last_success_watermark, message, finished_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now())
		RETURNING id, job_key, source, status, records_ok, records_failed, watermark_ts, last_success_watermark, message, started_at, finished_at`,
		jobKey, source, status, okCnt, failCnt, &now, nextWatermark, message).Scan(
		&run.ID, &run.JobKey, &run.Source, &run.Status, &run.RecordsOK, &run.RecordsFailed,
		&run.WatermarkTs, &run.LastSuccessWatermark, &run.Message, &run.StartedAt, &run.FinishedAt)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *PGStore) ListSyncJobRuns(ctx context.Context, limit int) ([]domain.SyncJobRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, job_key, source, status, records_ok, records_failed, watermark_ts, last_success_watermark, message, started_at, finished_at
		FROM sync_job_runs ORDER BY started_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.SyncJobRun
	for rows.Next() {
		var r domain.SyncJobRun
		if err := rows.Scan(&r.ID, &r.JobKey, &r.Source, &r.Status, &r.RecordsOK, &r.RecordsFailed,
			&r.WatermarkTs, &r.LastSuccessWatermark, &r.Message, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Monthly Water-Leak & Incident Duration Statistics (Shanghai [start, end)) ---

func (s *PGStore) GetMonthlyDurationStats(ctx context.Context, month string) ([]domain.MonthlyDurationStat, error) {
	start, end, _ := ShanghaiMonthBounds(month)
	rows, err := s.Pool.Query(ctx, `
		SELECT inc.category, l.name, count(*)::int, COALESCE(sum(inc.downtime_minutes),0)::int, COALESCE(max(inc.downtime_minutes),0)::int
		FROM incidents inc
		JOIN locations l ON l.id = inc.location_id
		WHERE inc.started_at >= $1 AND inc.started_at < $2
		GROUP BY inc.category, l.name
		ORDER BY sum(inc.downtime_minutes) DESC`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MonthlyDurationStat
	for rows.Next() {
		var st domain.MonthlyDurationStat
		if err := rows.Scan(&st.Category, &st.LocationName, &st.EventCount, &st.TotalMinutes, &st.MaxSingleMinutes); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// --- Event Engine: Dedup, Auto-Resolve, Maintenance Windows & Archival ---

func (s *PGStore) IngestEventWithEngine(ctx context.Context, ev *domain.Event) error {
	if ev.DedupKey == "" {
		ev.DedupKey = fmt.Sprintf("%s:%s:%s", ev.EventType, derefStr(ev.DeviceID), ev.IfName)
	}
	// Auto-resolve matching open alerts when recovery event arrives
	recoveryMap := map[string]string{
		"link_up":      "link_down",
		"water_dry":    "water_leak",
		"ups_online":   "ups_on_battery",
		"temp_normal":  "high_temp",
	}
	if targetFault, isRecovery := recoveryMap[ev.EventType]; isRecovery && ev.DeviceID != nil {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE events SET resolved_at = now()
			WHERE resolved_at IS NULL AND device_id = $1 AND event_type = $2`, *ev.DeviceID, targetFault)
	}

	// Check active maintenance window suppression
	var inMaint bool
	_ = s.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM maintenance_windows
			WHERE now() >= start_at AND now() <= end_at
			  AND ((location_id IS NOT NULL AND location_id = $1) OR (device_id IS NOT NULL AND device_id = $2))
		)`, ev.LocationID, ev.DeviceID).Scan(&inMaint)
	ev.Suppressed = inMaint

	// Deduplicate still-open event by dedup_key (increment hit_count instead of spamming rows)
	if ev.Severity != "info" && ev.DedupKey != "" {
		var existingID int64
		var existingTime time.Time
		err := s.Pool.QueryRow(ctx, `
			UPDATE events
			SET hit_count = hit_count + 1, summary = $2, occurred_at = now(), suppressed = $3
			WHERE id = (
				SELECT id FROM events WHERE dedup_key = $1 AND resolved_at IS NULL ORDER BY occurred_at DESC LIMIT 1
			)
			RETURNING id, occurred_at`, ev.DedupKey, ev.Summary, ev.Suppressed).Scan(&existingID, &existingTime)
		if err == nil {
			ev.ID = existingID
			ev.OccurredAt = existingTime
			return nil
		}
	}

	detailJSON, _ := json.Marshal(ev.Detail)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO events (occurred_at, location_id, device_id, device_name, interface_id, if_name, event_type, severity, source, summary, detail, dedup_key, suppressed)
		VALUES (COALESCE(NULLIF($1, '0001-01-01T00:00:00Z'::timestamptz), now()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, occurred_at`,
		ev.OccurredAt, ev.LocationID, ev.DeviceID, ev.DeviceName, ev.InterfaceID, ev.IfName,
		ev.EventType, ev.Severity, ev.Source, ev.Summary, detailJSON, ev.DedupKey, ev.Suppressed,
	).Scan(&ev.ID, &ev.OccurredAt)
}

func (s *PGStore) ArchiveOldResolvedEvents(ctx context.Context, olderThanDays int) (int64, error) {
	if olderThanDays <= 0 {
		olderThanDays = 30
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cutoff := time.Now().AddDate(0, 0, -olderThanDays)
	tag, err := tx.Exec(ctx, `
		WITH moved AS (
			DELETE FROM events
			WHERE resolved_at IS NOT NULL AND occurred_at < $1
			RETURNING *
		)
		INSERT INTO events_archive SELECT * FROM moved`, cutoff)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *PGStore) ListMaintenanceWindows(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, location_id, device_id, title, start_at, end_at, created_by, created_at FROM maintenance_windows ORDER BY end_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.MaintenanceWindow
	for rows.Next() {
		var w domain.MaintenanceWindow
		if err := rows.Scan(&w.ID, &w.LocationID, &w.DeviceID, &w.Title, &w.StartAt, &w.EndAt, &w.CreatedBy, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateMaintenanceWindow(ctx context.Context, w *domain.MaintenanceWindow) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO maintenance_windows (location_id, device_id, title, start_at, end_at, created_by)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, created_at`,
		w.LocationID, w.DeviceID, w.Title, w.StartAt, w.EndAt, w.CreatedBy).Scan(&w.ID, &w.CreatedAt)
}

func (s *PGStore) DeleteMaintenanceWindow(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM maintenance_windows WHERE id = $1`, id)
	return err
}

// --- Cables, Patch Panels & A/B Power Redundancy Audit ---

func (s *PGStore) ListCables(ctx context.Context) ([]domain.Cable, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.label, c.cable_type, c.color, c.a_device_id, da.name, c.a_port_name,
		       c.b_device_id, db.name, c.b_port_name, c.length_m, c.verified_in_field, c.notes, c.created_at
		FROM cables c
		JOIN devices da ON da.id = c.a_device_id
		JOIN devices db ON db.id = c.b_device_id
		ORDER BY c.label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Cable
	for rows.Next() {
		var c domain.Cable
		if err := rows.Scan(&c.ID, &c.Label, &c.CableType, &c.Color, &c.ADeviceID, &c.ADeviceName, &c.APortName,
			&c.BDeviceID, &c.BDeviceName, &c.BPortName, &c.LengthM, &c.VerifiedInField, &c.Notes, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateCable(ctx context.Context, c *domain.Cable) error {
	if c.Color == "" {
		c.Color = "#38bdf8"
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO cables (label, cable_type, color, a_device_id, a_port_name, b_device_id, b_port_name, length_m, verified_in_field, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id, created_at`,
		c.Label, c.CableType, c.Color, c.ADeviceID, c.APortName, c.BDeviceID, c.BPortName, c.LengthM, c.VerifiedInField, c.Notes).Scan(&c.ID, &c.CreatedAt)
}

func (s *PGStore) VerifyCable(ctx context.Context, id string, verified bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE cables SET verified_in_field = $2 WHERE id = $1`, id, verified)
	return err
}

func (s *PGStore) ListPatchPorts(ctx context.Context) ([]domain.PatchPort, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT p.id, p.device_id, d.name, p.port_name, p.face, p.peer_port_label, p.cable_label
		FROM patch_ports p JOIN devices d ON d.id = p.device_id
		ORDER BY d.name, p.face, p.port_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PatchPort
	for rows.Next() {
		var p domain.PatchPort
		if err := rows.Scan(&p.ID, &p.DeviceID, &p.DeviceName, &p.PortName, &p.Face, &p.PeerPortLabel, &p.CableLabel); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DetectPseudoRedundantPower audits A/B power feeds: flags devices whose A and B feeds trace to the SAME UPS!
func DetectPseudoRedundantPower(feeds []domain.PowerFeed, locationByDev map[string]string) []domain.PowerRedundancyFinding {
	type pair struct {
		devName string
		a, b    *domain.PowerFeed
	}
	byDev := make(map[string]*pair)
	for i := range feeds {
		f := feeds[i]
		p := byDev[f.DeviceID]
		if p == nil {
			p = &pair{devName: f.DeviceName}
			byDev[f.DeviceID] = p
		}
		if f.FeedSlot == "A" {
			p.a = &f
		} else if f.FeedSlot == "B" {
			p.b = &f
		}
	}
	var out []domain.PowerRedundancyFinding
	for devID, p := range byDev {
		f := domain.PowerRedundancyFinding{
			DeviceID:     devID,
			DeviceName:   p.devName,
			LocationName: locationByDev[devID],
		}
		if p.a != nil {
			f.FeedAUPS = p.a.UpstreamUPS
		}
		if p.b != nil {
			f.FeedBUPS = p.b.UpstreamUPS
		}
		switch {
		case p.a == nil || p.b == nil:
			f.Status = "single_feed"
			f.Detail = "缺少 A 或 B 路电源接入记录"
		case p.a.UpstreamUPSID != nil && p.b.UpstreamUPSID != nil && *p.a.UpstreamUPSID == *p.b.UpstreamUPSID:
			f.Status = "pseudo_redundant"
			f.Detail = "伪双电源：A/B 两路接入同一台 UPS (" + f.FeedAUPS + ")"
		default:
			f.Status = "redundant"
			f.Detail = "A/B 独立双路供电正常"
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Status < out[j].Status })
	return out
}

func (s *PGStore) AuditPowerRedundancy(ctx context.Context) ([]domain.PowerRedundancyFinding, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT pf.id, pf.device_id, d.name, pf.feed_slot, pf.upstream_ups_id, COALESCE(u.name,''), pf.upstream_pdu_id, pf.circuit_breaker, l.name
		FROM power_feeds pf
		JOIN devices d ON d.id = pf.device_id
		JOIN locations l ON l.id = d.room_id
		LEFT JOIN devices u ON u.id = pf.upstream_ups_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var feeds []domain.PowerFeed
	locByDev := make(map[string]string)
	for rows.Next() {
		var pf domain.PowerFeed
		var locName string
		if err := rows.Scan(&pf.ID, &pf.DeviceID, &pf.DeviceName, &pf.FeedSlot, &pf.UpstreamUPSID, &pf.UpstreamUPS, &pf.UpstreamPDUID, &pf.CircuitBreaker, &locName); err != nil {
			return nil, err
		}
		locByDev[pf.DeviceID] = locName
		feeds = append(feeds, pf)
	}
	return DetectPseudoRedundantPower(feeds, locByDev), rows.Err()
}

// --- ltree Location Path Sync & Peripheral Printers ---

var nonLtreeChar = regexp.MustCompile(`[^a-zA-Z0-9_]+`)

func sanitizeLtreeLabel(code string) string {
	s := nonLtreeChar.ReplaceAllString(strings.TrimSpace(code), "_")
	s = strings.Trim(s, "_")
	if s == "" {
		return "NODE"
	}
	return s
}

func (s *PGStore) SyncLocationLtreePaths(ctx context.Context) error {
	rows, err := s.Pool.Query(ctx, `SELECT id::text, parent_id::text, code FROM locations`)
	if err != nil {
		return err
	}
	type node struct{ id, parent, code string }
	byID := make(map[string]node)
	for rows.Next() {
		var id, code string
		var pid *string
		if rows.Scan(&id, &pid, &code) == nil {
			p := ""
			if pid != nil {
				p = *pid
			}
			byID[id] = node{id: id, parent: p, code: code}
		}
	}
	rows.Close()

	var buildPath func(id string, depth int) string
	buildPath = func(id string, depth int) string {
		if depth > 10 {
			return "ROOT"
		}
		n, ok := byID[id]
		if !ok {
			return ""
		}
		lbl := sanitizeLtreeLabel(n.code)
		if n.parent == "" {
			return lbl
		}
		return buildPath(n.parent, depth+1) + "." + lbl
	}

	for id := range byID {
		p := buildPath(id, 0)
		_, _ = s.Pool.Exec(ctx, `UPDATE locations SET path_ltree = $2::ltree WHERE id = $1`, id, p)
	}
	return nil
}

func (s *PGStore) ListPrinters(ctx context.Context) ([]domain.PeripheralPrinter, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT p.id, p.location_id, l.name, p.name, p.model, p.ip_address,
		       p.fault_count_30d, p.jam_count_30d, p.offline_minutes_30d, p.availability_pct, p.status, p.last_checked_at
		FROM peripheral_printers p
		JOIN locations l ON l.id = p.location_id
		ORDER BY p.availability_pct ASC, p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PeripheralPrinter
	for rows.Next() {
		var pr domain.PeripheralPrinter
		if err := rows.Scan(&pr.ID, &pr.LocationID, &pr.LocationName, &pr.Name, &pr.Model, &pr.IPAddress,
			&pr.FaultCount30d, &pr.JamCount30d, &pr.OfflineMinutes30d, &pr.AvailabilityPct, &pr.Status, &pr.LastCheckedAt); err != nil {
			return nil, err
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

func (s *PGStore) CreatePrinter(ctx context.Context, pr *domain.PeripheralPrinter) error {
	if pr.AvailabilityPct <= 0 {
		pr.AvailabilityPct = 100.0
	}
	if pr.Status == "" {
		pr.Status = "online"
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO peripheral_printers (location_id, name, model, ip_address, fault_count_30d, jam_count_30d, offline_minutes_30d, availability_pct, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id, last_checked_at`,
		pr.LocationID, pr.Name, pr.Model, pr.IPAddress, pr.FaultCount30d, pr.JamCount30d, pr.OfflineMinutes30d, pr.AvailabilityPct, pr.Status).Scan(&pr.ID, &pr.LastCheckedAt)
}

// SeedEnhancementDemoData populates cables, patch panels, A/B power feeds, 95th reports, ISP anomaly samples, sync jobs & printers idempotently.
func (s *PGStore) SeedEnhancementDemoData(ctx context.Context) error {
	_ = s.SyncLocationLtreePaths(ctx)

	var cnt int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM cables`).Scan(&cnt); err != nil || cnt > 0 {
		return err
	}

	roomIDByCode := make(map[string]string)
	rRows, _ := s.Pool.Query(ctx, `SELECT code, id::text FROM locations WHERE type = 'room'`)
	for rRows.Next() {
		var code, id string
		if rRows.Scan(&code, &id) == nil {
			roomIDByCode[code] = id
		}
	}
	rRows.Close()

	devByName := make(map[string]string)
	dRows, _ := s.Pool.Query(ctx, `SELECT name, id::text FROM devices`)
	for dRows.Next() {
		var n, id string
		if dRows.Scan(&n, &id) == nil {
			devByName[n] = id
		}
	}
	dRows.Close()

	// Seed cables + patch ports if core switches exist
	sw1 := devByName["BJ-A3F-SW01"]
	sw2 := devByName["BJ-A3F-SW02"]
	upsA := devByName["BJ-A3F-UPS01"]
	if sw1 != "" && sw2 != "" {
		lenM := 3.5
		_ = s.CreateCable(ctx, &domain.Cable{
			Label: "CAB-BJ-TRK-01", CableType: "fiber_sm", Color: "#38bdf8",
			ADeviceID: sw1, APortName: "XGigabitEthernet0/0/1",
			BDeviceID: sw2, BPortName: "XGigabitEthernet0/0/1",
			LengthM: &lenM, VerifiedInField: true, Notes: "核心上联主链路",
		})
		_ = s.CreateCable(ctx, &domain.Cable{
			Label: "CAB-BJ-TRK-02", CableType: "dac", Color: "#10b981",
			ADeviceID: sw1, APortName: "XGigabitEthernet0/0/2",
			BDeviceID: sw2, BPortName: "XGigabitEthernet0/0/2",
			LengthM: &lenM, VerifiedInField: false, Notes: "待现场复核标签",
		})
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO patch_ports (device_id, port_name, face, peer_port_label, cable_label)
			VALUES ($1,'P-01','front','工区 3F-001','CAB-BJ-TRK-01'),($1,'P-01','rear','SW01 Gi0/0/1','CAB-BJ-TRK-01')
			ON CONFLICT DO NOTHING`, sw1)
	}

	// Seed A/B Power Feeds (deliberately seed BJ-A3F-SW01 on pseudo-redundant single UPS!)
	if sw1 != "" && upsA != "" {
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, circuit_breaker)
			VALUES ($1,'A',$2,'QF-A1'),($1,'B',$2,'QF-A2')
			ON CONFLICT DO NOTHING`, sw1, upsA)
	}
	if sw2 != "" && upsA != "" {
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, circuit_breaker)
			VALUES ($1,'A',$2,'QF-B1')
			ON CONFLICT DO NOTHING`, sw2, upsA)
	}

	// Seed 95th percentile reports for existing circuits
	_, _, curMonth := ShanghaiMonthBounds("")
	cRows, _ := s.Pool.Query(ctx, `SELECT id::text, bandwidth_mbps, role FROM circuits`)
	for cRows.Next() {
		var cid, role string
		var bw int
		if cRows.Scan(&cid, &bw, &role) == nil {
			factor := 0.68
			if role == "backup" {
				factor = 0.24
			}
			samples := []float64{float64(bw) * factor, float64(bw) * (factor + 0.14), float64(bw) * (factor - 0.08), float64(bw) * (factor + 0.03), float64(bw) * (factor - 0.02)}
			rawPk, p95 := Calculate95thPeak(samples)
			util := math.Round((p95/float64(bw))*1000) / 10
			_, _ = s.Pool.Exec(ctx, `
				INSERT INTO circuit_peak95_reports (circuit_id, month, raw_peak_mbps, peak95_mbps, committed_mbps, utilization_pct, sample_count)
				VALUES ($1,$2,$3,$4,$5,$6,8640) ON CONFLICT DO NOTHING`, cid, curMonth, rawPk, p95, bw, util)
		}
	}
	cRows.Close()

	// Seed ISP on_anomaly minute summaries (1 normal compact + 1 anomalous with second-level raw evidence)
	if bjA := roomIDByCode["ROOM-BJ-A3F"]; bjA != "" {
		_, _ = s.IngestISPMinute(ctx, bjA, nil, "114.114.114.114", time.Now().Add(-5*time.Minute), 12.4, 15.2, 1.8, 0, nil)
		_, _ = s.IngestISPMinute(ctx, bjA, nil, "223.5.5.5", time.Now().Add(-2*time.Minute), 118.5, 240.0, 26.4, 5.0, []any{
			map[string]any{"sec": "14:04:10", "rtt_ms": 240.0, "loss": 1},
			map[string]any{"sec": "14:04:22", "rtt_ms": 142.0, "loss": 0},
		})
	}

	// Seed Sync Job Runs & Peripheral Printers
	_, _ = s.RecordSyncJobRun(ctx, "zabbix_ups_sync", "zabbix", "success", 12, 0, "同步 12 个城市 UPS 负载与电池指标完成")
	_, _ = s.RecordSyncJobRun(ctx, "ha_temp_sync", "home_assistant", "partial", 14, 1, "深圳 4F 传感器接口超时，已保留上次成功水位线")

	if bjA := roomIDByCode["ROOM-BJ-A3F"]; bjA != "" {
		_ = s.CreatePrinter(ctx, &domain.PeripheralPrinter{
			LocationID: bjA, Name: "BJ-A3F-PRT01 (行政打印)", Model: "HP LaserJet M428fdn",
			IPAddress: "10.10.3.180", FaultCount30d: 4, JamCount30d: 3, OfflineMinutes30d: 25, AvailabilityPct: 98.9, Status: "warning",
		})
	}
	if sh := roomIDByCode["ROOM-SH-2F"]; sh != "" {
		_ = s.CreatePrinter(ctx, &domain.PeripheralPrinter{
			LocationID: sh, Name: "SH-2F-PRT01 (合同打印)", Model: "Canon iR-ADV C3525",
			IPAddress: "10.20.2.181", FaultCount30d: 1, JamCount30d: 1, OfflineMinutes30d: 0, AvailabilityPct: 99.8, Status: "online",
		})
	}

	return nil
}

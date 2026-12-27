package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"dcim/internal/domain"
)

// --- Monthly Report Generator (Strict [MonthStart, NextMonthStart) Filtering + Immutable Snapshots) ---

func (s *PGStore) BuildMonthlyReport(ctx context.Context, month string, scope *domain.ScopeFilter) (*domain.MonthlyReport, error) {
	monthStart, monthEnd, normMonth := ShanghaiMonthBounds(month)
	ov, err := s.BuildGovernanceOverview(ctx, false, scope)
	if err != nil {
		return nil, err
	}

	allInsps, err := s.ListInspections(ctx, "", scope)
	if err != nil {
		return nil, fmt.Errorf("list report inspections: %w", err)
	}
	completedInMonth := make([]domain.Inspection, 0)
	for _, ins := range allInsps {
		if ins.Status == "completed" && ins.CompletedAt != nil && !ins.CompletedAt.Before(monthStart) && ins.CompletedAt.Before(monthEnd) {
			completedInMonth = append(completedInMonth, ins)
		}
	}

	// Point-in-time overdue evaluation as of end of requested month
	rRows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.code, r.location_id, l.name, r.title, r.risk_level, r.owner_name,
		       r.vendor_id, COALESCE(v.name,''), to_char(r.due_date,'YYYY-MM-DD'), r.status, r.escalated_to_hq
		FROM rectifications r
		JOIN locations l ON l.id = r.location_id
		LEFT JOIN vendors v ON v.id = r.vendor_id
		WHERE r.created_at < $1
		  AND (r.status <> 'verified' OR r.verified_at IS NULL OR r.verified_at >= $1)
		  AND r.due_date < ($1 AT TIME ZONE 'Asia/Shanghai')::date
		ORDER BY r.due_date ASC`, monthEnd)
	if err != nil {
		return nil, fmt.Errorf("list report overdue rectifications: %w", err)
	}
	defer rRows.Close()
	overdueInMonth := make([]domain.Rectification, 0)
	for rRows.Next() {
		var r domain.Rectification
		if err := rRows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.Title, &r.RiskLevel, &r.OwnerName,
			&r.VendorID, &r.VendorName, &r.DueDate, &r.Status, &r.EscalatedToHQ); err != nil {
			return nil, fmt.Errorf("scan report overdue rectification: %w", err)
		}
		if scope != nil && scope.VendorID != "" {
			if r.VendorID == nil || *r.VendorID != scope.VendorID {
				continue
			}
		} else if !scope.AllowsLocation(r.LocationID) {
			continue
		}
		r.IsOverdue = true
		overdueInMonth = append(overdueInMonth, r)
	}
	if err := rRows.Err(); err != nil {
		return nil, fmt.Errorf("read report overdue rectifications: %w", err)
	}

	allIncs, err := s.ListIncidents(ctx, "", "", "", "", "", scope)
	if err != nil {
		return nil, fmt.Errorf("list report incidents: %w", err)
	}
	incsInMonth := make([]domain.Incident, 0)
	for _, inc := range allIncs {
		if !inc.StartedAt.Before(monthStart) && inc.StartedAt.Before(monthEnd) {
			incsInMonth = append(incsInMonth, inc)
		}
	}

	rep := &domain.MonthlyReport{
		Month:                 normMonth,
		GeneratedAt:           time.Now(),
		RollingCoveragePct:    ov.RollingCoveragePct,
		CompletedInspections:  completedInMonth,
		OverdueRectifications: overdueInMonth,
		RecentIncidents:       incsInMonth,
		HQEscalations:         make([]string, 0),
	}
	for _, r := range overdueInMonth {
		if r.EscalatedToHQ || r.RiskLevel == "critical" {
			rep.HQEscalations = append(rep.HQEscalations, fmt.Sprintf("[%s] %s（%s，截止 %s，责任方：%s）", r.Code, r.Title, r.LocationName, r.DueDate, r.OwnerName))
		}
	}
	for _, inc := range incsInMonth {
		if inc.HQCoordinationNote != "" {
			rep.HQEscalations = append(rep.HQEscalations, fmt.Sprintf("[%s] %s：%s", inc.Code, inc.LocationName, inc.HQCoordinationNote))
		}
	}
	rep.Markdown = RenderMonthlyReportMarkdown(rep)
	return rep, nil
}

func (s *PGStore) ArchiveMonthlyReport(ctx context.Context, month, actor, scopeKey string, scope *domain.ScopeFilter) (*domain.MonthlyReportSnapshot, error) {
	rep, err := s.BuildMonthlyReport(ctx, month, scope)
	if err != nil {
		return nil, err
	}
	var nextVer int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM monthly_report_snapshots
		WHERE month = $1 AND scope_key = $2`, rep.Month, scopeKey).Scan(&nextVer); err != nil {
		return nil, fmt.Errorf("read next monthly report version: %w", err)
	}

	statsRaw, _ := json.Marshal(domain.JSONMap{
		"rolling_coverage_pct": rep.RollingCoveragePct,
		"completed_count":      len(rep.CompletedInspections),
		"overdue_count":        len(rep.OverdueRectifications),
		"incident_count":       len(rep.RecentIncidents),
		"hq_escalation_count":  len(rep.HQEscalations),
	})
	var snap domain.MonthlyReportSnapshot
	snap.Month = rep.Month
	snap.Version = nextVer
	snap.ScopeKey = scopeKey
	snap.GeneratedBy = actor
	snap.Title = fmt.Sprintf("职场基础设施治理月报 %s v%d", rep.Month, nextVer)
	snap.Markdown = rep.Markdown
	err = s.Pool.QueryRow(ctx, `
		INSERT INTO monthly_report_snapshots (month, version, scope_key, generated_by, title, markdown, stats_json)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		snap.Month, snap.Version, snap.ScopeKey, snap.GeneratedBy, snap.Title, snap.Markdown, statsRaw).Scan(&snap.ID, &snap.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *PGStore) ListMonthlyReportSnapshots(ctx context.Context, scopeKey string) ([]domain.MonthlyReportSnapshot, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, month, version, scope_key, generated_by, title, markdown, stats_json, created_at
		FROM monthly_report_snapshots
		WHERE ($1 = '' OR scope_key = $1)
		ORDER BY month DESC, version DESC LIMIT 30`, scopeKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.MonthlyReportSnapshot, 0)
	for rows.Next() {
		var sn domain.MonthlyReportSnapshot
		var raw []byte
		if err := rows.Scan(&sn.ID, &sn.Month, &sn.Version, &sn.ScopeKey, &sn.GeneratedBy, &sn.Title, &sn.Markdown, &raw, &sn.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &sn.StatsJSON)
		out = append(out, sn)
	}
	return out, rows.Err()
}

// --- Monthly Spot-Check Plan Generator (Mandatory Pool + Auditable Deterministic Random Sampling) ---

func (s *PGStore) GenerateInspectionPlan(ctx context.Context, month, actor string, targetCoveragePct float64, seed int64, scope *domain.ScopeFilter) (*domain.InspectionPlan, error) {
	if targetCoveragePct <= 0 {
		targetCoveragePct = 40
	}
	if seed == 0 {
		seed = time.Now().UnixNano() % 1000000
	}
	_, _, normMonth := ShanghaiMonthBounds(month)
	ov, err := s.BuildGovernanceOverview(ctx, false, scope)
	if err != nil {
		return nil, err
	}
	weights := s.GetGovernanceRiskWeights(ctx)

	var mandatory []domain.InspectionPlanItem
	var candidateSites []domain.WorkplaceRiskSummary
	candidateNames := make([]string, 0)
	for _, ws := range ov.Workplaces {
		reason := ""
		switch {
		case ws.OverdueCount > 0 || ws.RiskTier == "critical":
			reason = "overdue"
		case ws.IsRecentlyRenovated:
			reason = "renovated"
		case ws.Incidents90d > 0:
			reason = "incident"
		case !ws.HasDualCircuits:
			reason = "single_circuit"
		}
		if reason != "" {
			mandatory = append(mandatory, domain.InspectionPlanItem{
				LocationID:      ws.LocationID,
				SiteName:        fmt.Sprintf("%s · %s", ws.CityName, ws.Name),
				SelectionReason: reason,
				RiskScore:       ws.RiskScore,
			})
		} else {
			candidateSites = append(candidateSites, ws)
			candidateNames = append(candidateNames, fmt.Sprintf("%s·%s(%d分)", ws.CityName, ws.Name, ws.RiskScore))
		}
	}

	targetTotal := int(math.Ceil(float64(len(ov.Workplaces)) * targetCoveragePct / 100.0))
	if targetTotal < len(mandatory) {
		targetTotal = len(mandatory)
	}
	rng := rand.New(rand.NewSource(seed))
	perm := rng.Perm(len(candidateSites))
	needRandom := targetTotal - len(mandatory)
	selected := append([]domain.InspectionPlanItem{}, mandatory...)
	for i := 0; i < len(perm) && i < needRandom; i++ {
		ws := candidateSites[perm[i]]
		selected = append(selected, domain.InspectionPlanItem{
			LocationID:      ws.LocationID,
			SiteName:        fmt.Sprintf("%s · %s", ws.CityName, ws.Name),
			SelectionReason: "random_sample",
			RiskScore:       ws.RiskScore,
		})
	}

	code := s.nextSeqCode(ctx, "PLN", "seq_plan_code")
	wJSON, _ := json.Marshal(weights)
	poolJSON, _ := json.Marshal(candidateNames)
	plan := &domain.InspectionPlan{
		Code:              code,
		Month:             normMonth,
		TargetCoveragePct: targetCoveragePct,
		RandomSeed:        seed,
		RiskWeights:       weights,
		CandidatePool:     candidateNames,
		CreatedBy:         actor,
		Items:             selected,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, `
		INSERT INTO inspection_plans (code, month, target_coverage_pct, random_seed, risk_weights, candidate_pool, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		plan.Code, plan.Month, plan.TargetCoveragePct, plan.RandomSeed, wJSON, poolJSON, plan.CreatedBy).Scan(&plan.ID, &plan.CreatedAt); err != nil {
		return nil, err
	}
	for i := range plan.Items {
		plan.Items[i].PlanID = plan.ID
		if err := tx.QueryRow(ctx, `
			INSERT INTO inspection_plan_items (plan_id, location_id, site_name, selection_reason, risk_score)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			plan.ID, plan.Items[i].LocationID, plan.Items[i].SiteName, plan.Items[i].SelectionReason, plan.Items[i].RiskScore).Scan(&plan.Items[i].ID); err != nil {
			return nil, fmt.Errorf("insert plan item: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *PGStore) ListInspectionPlans(ctx context.Context, scope *domain.ScopeFilter) ([]domain.InspectionPlan, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, code, month, target_coverage_pct, random_seed, risk_weights, candidate_pool, created_by, created_at
		FROM inspection_plans ORDER BY created_at DESC LIMIT 12`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.InspectionPlan, 0)
	for rows.Next() {
		var p domain.InspectionPlan
		var wRaw, poolRaw []byte
		if err := rows.Scan(&p.ID, &p.Code, &p.Month, &p.TargetCoveragePct, &p.RandomSeed, &wRaw, &poolRaw, &p.CreatedBy, &p.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(wRaw, &p.RiskWeights)
		_ = json.Unmarshal(poolRaw, &p.CandidatePool)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for index := range out {
		p := &out[index]
		iRows, err := s.Pool.Query(ctx, `SELECT id, plan_id, location_id::text, site_name, selection_reason, risk_score, inspection_id::text
            FROM inspection_plan_items WHERE plan_id = $1 ORDER BY risk_score DESC`, p.ID)
		if err != nil {
			return nil, err
		}
		for iRows.Next() {
			var it domain.InspectionPlanItem
			if err := iRows.Scan(&it.ID, &it.PlanID, &it.LocationID, &it.SiteName, &it.SelectionReason, &it.RiskScore, &it.InspectionID); err != nil {
				iRows.Close()
				return nil, err
			}
			if scope.AllowsLocation(it.LocationID) {
				p.Items = append(p.Items, it)
			}
		}
		err = iRows.Err()
		iRows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func RenderMonthlyReportMarkdown(rep *domain.MonthlyReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 多城市职场基础设施治理月报（%s）\n\n", rep.Month)
	fmt.Fprintf(&b, "> 生成时间：%s | 90 天滚动飞检覆盖率：**%.1f%%**\n\n", rep.GeneratedAt.Format("2006-01-02 15:04"), rep.RollingCoveragePct)

	b.WriteString("## 一、 飞检与验收执行情况\n\n| 编号 | 职场 | 类型 | 模板 | 状态 | 得分 |\n| :--- | :--- | :--- | :--- | :--- | :--- |\n")
	for _, i := range rep.CompletedInspections {
		sc := "-"
		if i.ScorePct != nil {
			sc = fmt.Sprintf("%.1f%%", *i.ScorePct)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", i.Code, i.LocationName, i.InspectionType, i.TemplateName, i.Status, sc)
	}

	b.WriteString("\n## 二、 逾期未闭环整改清单\n\n")
	if len(rep.OverdueRectifications) == 0 {
		b.WriteString("- 本月无逾期未闭环整改项。\n")
	} else {
		b.WriteString("| 整改单 | 职场 | 风险 | 问题描述 | 责任人/供应商 | 截止日期 |\n| :--- | :--- | :--- | :--- | :--- | :--- |\n")
		for _, r := range rep.OverdueRectifications {
			resp := r.OwnerName
			if r.VendorName != "" {
				resp = fmt.Sprintf("%s / %s", r.OwnerName, r.VendorName)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", r.Code, r.LocationName, strings.ToUpper(r.RiskLevel), r.Title, resp, r.DueDate)
		}
	}

	b.WriteString("\n## 三、 故障复盘与同类隐患摘要\n\n")
	for _, inc := range rep.RecentIncidents {
		fmt.Fprintf(&b, "- **[%s · %s] %s（%s）**：中断 %d 分钟，影响 %d 工位；根因：%s；改进：%s\n",
			inc.Code, strings.ToUpper(inc.Severity), inc.Title, inc.LocationName, inc.DowntimeMinutes, inc.AffectedWorkstations, inc.RootCause, inc.ActionItems)
	}

	b.WriteString("\n## 四、 需本部协调推进事项\n\n")
	if len(rep.HQEscalations) == 0 {
		b.WriteString("- 暂无需要本部跨部门升级协调事项。\n")
	} else {
		for _, item := range rep.HQEscalations {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	return b.String()
}

// ScanAndEscalateOverdueRectifications atomically marks overdue open rectifications as escalated_to_hq=true
// (using Asia/Shanghai calendar date), records audit entries, and returns both newly escalated items and
// open items due within the next 48 hours for proactive reminders.
func (s *PGStore) ScanAndEscalateOverdueRectifications(ctx context.Context) (escalated []domain.Rectification, dueSoon []domain.Rectification, err error) {
	policy, err := s.GetEscalationPolicy(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !policy.Enabled {
		return nil, nil, nil
	}
	if policy.L1OverdueDays <= 0 {
		policy.L1OverdueDays = 3
	}
	if policy.L2OverdueDays <= policy.L1OverdueDays {
		policy.L2OverdueDays = policy.L1OverdueDays + 4
	}
	todayStr := time.Now().In(ShanghaiLoc).Format("2006-01-02")
	cutoff := time.Now().In(ShanghaiLoc).AddDate(0, 0, -policy.L2OverdueDays).Format("2006-01-02")
	soonStr := time.Now().In(ShanghaiLoc).AddDate(0, 0, 2).Format("2006-01-02")

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		UPDATE rectifications r
		SET escalated_to_hq = true, updated_at = now()
		FROM locations l
		WHERE r.location_id = l.id
		  AND r.status <> 'verified'
		  AND r.escalated_to_hq = false
		  AND r.due_date <= $1::date
          AND (NOT $2 OR NOT EXISTS (SELECT FROM maintenance_windows m WHERE now() >= m.start_at AND now() < m.end_at AND (m.location_id IS NULL OR m.location_id = r.location_id)))
		RETURNING r.id::text, r.code, r.location_id::text, l.name, r.title, r.risk_level, r.owner_name, to_char(r.due_date, 'YYYY-MM-DD'), r.status`, cutoff, policy.RespectMaintenanceSilence)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var r domain.Rectification
		if scanErr := rows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.Title, &r.RiskLevel, &r.OwnerName, &r.DueDate, &r.Status); scanErr != nil {
			rows.Close()
			return nil, nil, scanErr
		}
		r.EscalatedToHQ = true
		r.IsOverdue = true
		escalated = append(escalated, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()

	for _, r := range escalated {
		diffJSON, _ := json.Marshal(map[string]any{"code": r.Code, "due_date": r.DueDate, "escalated_to_hq": true})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
			VALUES ('scheduler', 'auto_escalate_overdue', 'rectification', $1, $2::jsonb)`,
			r.ID, diffJSON)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}

	soonRows, err := s.Pool.Query(ctx, `
		SELECT r.id::text, r.code, r.location_id::text, l.name, r.title, r.risk_level, r.owner_name, to_char(r.due_date, 'YYYY-MM-DD'), r.status
		FROM rectifications r
		JOIN locations l ON l.id = r.location_id
		WHERE r.status <> 'verified'
		  AND r.due_date >= $1::date
		  AND r.due_date <= $2::date
		ORDER BY r.due_date ASC`, todayStr, soonStr)
	if err != nil {
		return escalated, nil, err
	}
	defer soonRows.Close()
	for soonRows.Next() {
		var r domain.Rectification
		if scanErr := soonRows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.Title, &r.RiskLevel, &r.OwnerName, &r.DueDate, &r.Status); scanErr != nil {
			return escalated, nil, scanErr
		}
		dueSoon = append(dueSoon, r)
	}
	return escalated, dueSoon, soonRows.Err()
}

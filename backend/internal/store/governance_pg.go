package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
)

// CalculateWorkplaceRiskScore computes a deterministic 0-100 risk score driving monthly spot-check scheduling.
func CalculateWorkplaceRiskScore(overdueRects, openHighRects, incidents90d, daysSinceInspect int, hasDualCircuits bool) (int, string, string) {
	score := overdueRects*25 + openHighRects*15 + incidents90d*12
	if daysSinceInspect > 30 {
		score += int(math.Min(25, float64(daysSinceInspect-30)*0.5))
	}
	if !hasDualCircuits {
		score += 10
	}
	if score > 100 {
		score = 100
	}

	tier := "low"
	rec := "低风险 · 纳入随机抽检池"
	switch {
	case score >= 65 || overdueRects > 0:
		tier = "critical"
		rec = "本月必检（存在逾期/重大隐患）"
	case score >= 40:
		tier = "high"
		rec = "优先飞检（近期故障或高危未闭环）"
	case daysSinceInspect >= 60:
		tier = "medium"
		rec = "建议轮巡（超 60 天未检查）"
	case score >= 20:
		tier = "medium"
		rec = "常规跟进"
	}
	return score, tier, rec
}

// RunAccessAudit compares active door access badge holders against departed staff names/IDs.
func RunAccessAudit(badgeLines, departedLines []string) domain.AccessAuditResult {
	depSet := make(map[string]bool)
	for _, raw := range departedLines {
		n := strings.TrimSpace(raw)
		if n != "" {
			depSet[strings.ToLower(n)] = true
		}
	}
	res := domain.AccessAuditResult{TotalDeparted: len(depSet)}
	for _, raw := range badgeLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		res.TotalBadgeHolders++
		parts := strings.Split(line, ",")
		holder := strings.TrimSpace(parts[0])
		dept := ""
		if len(parts) > 1 {
			dept = strings.TrimSpace(parts[1])
		}
		if depSet[strings.ToLower(holder)] {
			res.Violations = append(res.Violations, domain.AccessAuditMatch{
				BadgeHolder: holder,
				Department:  dept,
				Reason:      "员工已离职但门禁权限未回收",
			})
		}
	}
	res.ViolationCount = len(res.Violations)
	return res
}

func (s *PGStore) GetUserSiteScopes(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT location_id::text FROM user_location_scopes WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

func (s *PGStore) BuildGovernanceOverview(ctx context.Context, telemetryEnabled bool, allowedLocations []string) (*domain.GovernanceOverview, error) {
	scopeSet := make(map[string]bool, len(allowedLocations))
	for _, id := range allowedLocations {
		scopeSet[id] = true
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT
			r.id::text,
			COALESCE(
				CASE WHEN p3.type = 'city' THEN p3.name END,
				CASE WHEN c.type = 'city' THEN c.name END,
				CASE WHEN b.type = 'city' THEN b.name END,
				p3.name, c.name, b.name, '未知城市'
			),
			r.code,
			r.name,
			(SELECT count(*) FROM racks rk WHERE rk.room_id = r.id),
			(SELECT count(*) FROM devices d WHERE d.room_id = r.id),
			(SELECT count(*) FROM rectifications rt WHERE rt.location_id = r.id AND rt.status <> 'verified'),
			(SELECT count(*) FROM rectifications rt WHERE rt.location_id = r.id AND rt.status <> 'verified' AND rt.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date),
			(SELECT count(*) FROM rectifications rt WHERE rt.location_id = r.id AND rt.status <> 'verified' AND rt.risk_level IN ('high','critical')),
			(SELECT count(*) FROM incidents inc WHERE inc.location_id = r.id AND inc.started_at > now() - interval '90 days'),
			(SELECT max(ins.completed_at) FROM inspections ins WHERE ins.location_id = r.id AND ins.status = 'completed'),
			(SELECT count(*) >= 2 FROM circuits cir WHERE cir.location_id = r.id AND cir.status = 'active')
		FROM locations r
		LEFT JOIN locations b ON b.id = r.parent_id
		LEFT JOIN locations c ON c.id = b.parent_id
		LEFT JOIN locations p3 ON p3.id = c.parent_id
		WHERE r.type = 'room'
		ORDER BY r.code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ov := &domain.GovernanceOverview{TelemetryEnabled: telemetryEnabled}
	covered90d := 0
	for rows.Next() {
		var ws domain.WorkplaceRiskSummary
		var openHigh int
		var lastInsp *time.Time
		if err := rows.Scan(
			&ws.LocationID, &ws.CityName, &ws.Code, &ws.Name,
			&ws.RackCount, &ws.DeviceCount,
			&ws.OpenRectifications, &ws.OverdueCount, &openHigh,
			&ws.Incidents90d, &lastInsp, &ws.HasDualCircuits,
		); err != nil {
			return nil, err
		}
		if len(scopeSet) > 0 && !scopeSet[ws.LocationID] {
			continue
		}
		if lastInsp != nil {
			ds := lastInsp.Format("2006-01-02")
			ws.LastInspectedDate = &ds
			ws.DaysSinceInspect = int(time.Since(*lastInsp).Hours() / 24)
			if ws.DaysSinceInspect <= 90 {
				covered90d++
			}
		} else {
			ws.DaysSinceInspect = 999
		}

		ws.RiskScore, ws.RiskTier, ws.ScheduleRecommendation = CalculateWorkplaceRiskScore(
			ws.OverdueCount, openHigh, ws.Incidents90d, ws.DaysSinceInspect, ws.HasDualCircuits,
		)
		ov.Workplaces = append(ov.Workplaces, ws)
		ov.TotalWorkplaces++
		if ws.RiskTier == "critical" || ws.RiskTier == "high" {
			ov.HighRiskWorkplaces++
		}
		ov.OpenRectifications += ws.OpenRectifications
		ov.OverdueRectifications += ws.OverdueCount
		ov.Incidents90d += ws.Incidents90d
	}
	if ov.TotalWorkplaces > 0 {
		ov.RollingCoveragePct = math.Round((float64(covered90d)/float64(ov.TotalWorkplaces))*1000) / 10
	}
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM rectifications WHERE status = 'submitted'`).Scan(&ov.PendingVerifyCount)

	sort.Slice(ov.Workplaces, func(i, j int) bool {
		return ov.Workplaces[i].RiskScore > ov.Workplaces[j].RiskScore
	})
	return ov, rows.Err()
}

// --- Vendors ---

func (s *PGStore) ListVendors(ctx context.Context) ([]domain.Vendor, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at FROM vendors ORDER BY service_type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Vendor
	for rows.Next() {
		var v domain.Vendor
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.ServiceType, &v.ContactName, &v.ContactPhone, &v.SLAHours, &raw, &v.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &v.Attrs)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateVendor(ctx context.Context, v *domain.Vendor) error {
	raw, _ := json.Marshal(v.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO vendors (code, name, service_type, contact_name, contact_phone, sla_hours, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,COALESCE($7,'{}'::jsonb)) RETURNING id, created_at`,
		v.Code, v.Name, v.ServiceType, v.ContactName, v.ContactPhone, v.SLAHours, raw).Scan(&v.ID, &v.CreatedAt)
}

// --- Circuits ---

func (s *PGStore) ListCircuits(ctx context.Context, locationID string) ([]domain.Circuit, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.location_id, l.name, c.vendor_id, COALESCE(v.name,''), c.carrier, c.circuit_code, c.role,
		       c.bandwidth_mbps, c.gateway_device_id, COALESCE(d.name,''), c.gateway_interface,
		       to_char(c.contract_expire, 'YYYY-MM-DD'), c.last_failover_sec, c.last_failover_tested, c.status, c.attrs
		FROM circuits c
		JOIN locations l ON l.id = c.location_id
		LEFT JOIN vendors v ON v.id = c.vendor_id
		LEFT JOIN devices d ON d.id = c.gateway_device_id
		WHERE ($1 = '' OR c.location_id::text = $1)
		ORDER BY l.code, c.role, c.circuit_code`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Circuit
	for rows.Next() {
		var c domain.Circuit
		var raw []byte
		if err := rows.Scan(&c.ID, &c.LocationID, &c.LocationName, &c.VendorID, &c.VendorName, &c.Carrier, &c.CircuitCode, &c.Role,
			&c.BandwidthMbps, &c.GatewayDeviceID, &c.GatewayDeviceName, &c.GatewayInterface,
			&c.ContractExpire, &c.LastFailoverSec, &c.LastFailoverTested, &c.Status, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &c.Attrs)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateCircuit(ctx context.Context, c *domain.Circuit) error {
	raw, _ := json.Marshal(c.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO circuits (location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, status, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,'')::date,COALESCE(NULLIF($10,''),'active'),COALESCE($11,'{}'::jsonb)) RETURNING id`,
		c.LocationID, c.VendorID, c.Carrier, c.CircuitCode, c.Role, c.BandwidthMbps, c.GatewayDeviceID, c.GatewayInterface,
		derefStr(c.ContractExpire), c.Status, raw).Scan(&c.ID)
}

// --- Workplace Zones (UPS Coverage) ---

func (s *PGStore) ListZones(ctx context.Context, locationID string) ([]domain.WorkplaceZone, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT z.id, z.location_id, l.name, z.name, z.workstation_count, z.ups_device_id, COALESCE(d.name,''),
		       z.target_runtime_min, z.actual_runtime_min, z.attrs
		FROM workplace_zones z
		JOIN locations l ON l.id = z.location_id
		LEFT JOIN devices d ON d.id = z.ups_device_id
		WHERE ($1 = '' OR z.location_id::text = $1)
		ORDER BY l.code, z.name`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.WorkplaceZone
	for rows.Next() {
		var z domain.WorkplaceZone
		var raw []byte
		if err := rows.Scan(&z.ID, &z.LocationID, &z.LocationName, &z.Name, &z.WorkstationCount,
			&z.UPSDeviceID, &z.UPSDeviceName, &z.TargetRuntimeMin, &z.ActualRuntimeMin, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &z.Attrs)
		out = append(out, z)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateZone(ctx context.Context, z *domain.WorkplaceZone) error {
	raw, _ := json.Marshal(z.Attrs)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO workplace_zones (location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,COALESCE($7,'{}'::jsonb)) RETURNING id`,
		z.LocationID, z.Name, z.WorkstationCount, z.UPSDeviceID, z.TargetRuntimeMin, z.ActualRuntimeMin, raw).Scan(&z.ID)
}

type CircuitImportRow struct {
	LocationCode    string
	Carrier         string
	CircuitCode     string
	Role            string
	BandwidthMbps   int
	Status          string
	LastFailoverSec *float64
}

// ParseCircuitsCSV parses CSV lines: location_code,carrier,circuit_code,role,bandwidth_mbps,status,last_failover_sec
func ParseCircuitsCSV(raw string) ([]CircuitImportRow, []string) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(raw)))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, []string{"CSV 解析失败: " + err.Error()}
	}
	var rows []CircuitImportRow
	var errs []string
	for idx, rec := range records {
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		first := strings.ToLower(strings.TrimSpace(rec[0]))
		if idx == 0 && (first == "location_code" || first == "职场编码" || first == "site") {
			continue
		}
		if len(rec) < 4 {
			errs = append(errs, fmt.Sprintf("第 %d 行字段不足（至少需 职场编码,运营商,专线号,主备角色）", idx+1))
			continue
		}
		role := strings.ToLower(strings.TrimSpace(rec[3]))
		if role != "primary" && role != "backup" && role != "dedicated" {
			role = "backup"
		}
		bw := 100
		if len(rec) > 4 && strings.TrimSpace(rec[4]) != "" {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(rec[4])); convErr == nil && parsed > 0 {
				bw = parsed
			}
		}
		status := "active"
		if len(rec) > 5 && strings.TrimSpace(rec[5]) != "" {
			st := strings.ToLower(strings.TrimSpace(rec[5]))
			if st == "active" || st == "degraded" || st == "down" || st == "expired" {
				status = st
			}
		}
		var failover *float64
		if len(rec) > 6 && strings.TrimSpace(rec[6]) != "" {
			if fv, convErr := strconv.ParseFloat(strings.TrimSpace(rec[6]), 64); convErr == nil && fv >= 0 {
				failover = &fv
			}
		}
		rows = append(rows, CircuitImportRow{
			LocationCode:    strings.TrimSpace(rec[0]),
			Carrier:         strings.TrimSpace(rec[1]),
			CircuitCode:     strings.TrimSpace(rec[2]),
			Role:            role,
			BandwidthMbps:   bw,
			Status:          status,
			LastFailoverSec: failover,
		})
	}
	return rows, errs
}

// ImportCircuitsCSV batch-upserts carrier circuits and external failover telemetry into PostgreSQL.
func (s *PGStore) ImportCircuitsCSV(ctx context.Context, rawCSV string) (int, []string, error) {
	parsed, errs := ParseCircuitsCSV(rawCSV)
	if len(parsed) == 0 {
		return 0, errs, nil
	}
	locRows, err := s.Pool.Query(ctx, `SELECT id::text, code FROM locations WHERE type = 'room'`)
	if err != nil {
		return 0, errs, err
	}
	locByCode := make(map[string]string)
	for locRows.Next() {
		var id, code string
		if locRows.Scan(&id, &code) == nil {
			locByCode[strings.ToUpper(code)] = id
		}
	}
	locRows.Close()

	applied := 0
	for _, row := range parsed {
		locID := locByCode[strings.ToUpper(row.LocationCode)]
		if locID == "" {
			errs = append(errs, fmt.Sprintf("未找到职场编码 %q（专线 %s 已跳过）", row.LocationCode, row.CircuitCode))
			continue
		}
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO circuits (location_id, carrier, circuit_code, role, bandwidth_mbps, status, last_failover_sec, last_failover_tested)
			VALUES ($1,$2,$3,$4,$5,$6,$7,CASE WHEN $7::double precision IS NOT NULL THEN now() ELSE NULL END)
			ON CONFLICT (location_id, circuit_code) DO UPDATE SET
				carrier = EXCLUDED.carrier,
				role = EXCLUDED.role,
				bandwidth_mbps = EXCLUDED.bandwidth_mbps,
				status = EXCLUDED.status,
				last_failover_sec = COALESCE(EXCLUDED.last_failover_sec, circuits.last_failover_sec),
				last_failover_tested = CASE WHEN EXCLUDED.last_failover_sec IS NOT NULL THEN now() ELSE circuits.last_failover_tested END`,
			locID, row.Carrier, row.CircuitCode, row.Role, row.BandwidthMbps, row.Status, row.LastFailoverSec)
		if err != nil {
			errs = append(errs, fmt.Sprintf("专线 %s 写入失败: %v", row.CircuitCode, err))
			continue
		}
		applied++
	}
	return applied, errs, nil
}

func (s *PGStore) ResolveRoomIDByCode(ctx context.Context, code string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id::text FROM locations WHERE UPPER(code) = UPPER($1) AND type = 'room' LIMIT 1`, strings.TrimSpace(code)).Scan(&id)
	return id, err
}

// --- Checklist Templates ---

func (s *PGStore) ListChecklists(ctx context.Context) ([]domain.ChecklistTemplate, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at
		FROM checklist_templates ORDER BY category, code, version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ChecklistTemplate
	for rows.Next() {
		var t domain.ChecklistTemplate
		var raw []byte
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Category, &t.Version, &t.Status, &t.Description,
			&raw, &t.CreatedBy, &t.ApprovedBy, &t.ApprovedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &t.Items)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateChecklist(ctx context.Context, t *domain.ChecklistTemplate) error {
	raw, _ := json.Marshal(t.Items)
	return s.Pool.QueryRow(ctx, `
		INSERT INTO checklist_templates (code, name, category, version, status, description, items, created_by)
		VALUES ($1,$2,$3,COALESCE(NULLIF($4,0),1),'draft',$5,$6,$7) RETURNING id, created_at`,
		t.Code, t.Name, t.Category, t.Version, t.Description, raw, t.CreatedBy).Scan(&t.ID, &t.CreatedAt)
}

func (s *PGStore) ApproveChecklist(ctx context.Context, id, approver string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE checklist_templates SET status = 'approved', approved_by = $2, approved_at = now() WHERE id = $1`, id, approver)
	return err
}

// --- Inspections & Items ---

func (s *PGStore) ListInspections(ctx context.Context, locationID string) ([]domain.Inspection, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.code, i.location_id, l.name, i.template_id, t.name, i.inspection_type, i.schedule_reason,
		       i.status, i.inspector, to_char(i.scheduled_date, 'YYYY-MM-DD'), i.completed_at, i.score_pct, i.summary, i.created_at,
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.result = 'pass'),
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id AND ii.result = 'fail'),
		       (SELECT count(*) FROM inspection_items ii WHERE ii.inspection_id = i.id)
		FROM inspections i
		JOIN locations l ON l.id = i.location_id
		JOIN checklist_templates t ON t.id = i.template_id
		WHERE ($1 = '' OR i.location_id::text = $1)
		ORDER BY i.scheduled_date DESC, i.created_at DESC`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Inspection
	for rows.Next() {
		var ins domain.Inspection
		if err := rows.Scan(&ins.ID, &ins.Code, &ins.LocationID, &ins.LocationName, &ins.TemplateID, &ins.TemplateName,
			&ins.InspectionType, &ins.ScheduleReason, &ins.Status, &ins.Inspector, &ins.ScheduledDate, &ins.CompletedAt,
			&ins.ScorePct, &ins.Summary, &ins.CreatedAt, &ins.PassCount, &ins.FailCount, &ins.TotalCount); err != nil {
			return nil, err
		}
		out = append(out, ins)
	}
	return out, rows.Err()
}

func (s *PGStore) GetInspectionDetail(ctx context.Context, id string) (*domain.Inspection, error) {
	var ins domain.Inspection
	err := s.Pool.QueryRow(ctx, `
		SELECT i.id, i.code, i.location_id, l.name, i.template_id, t.name, i.inspection_type, i.schedule_reason,
		       i.status, i.inspector, to_char(i.scheduled_date, 'YYYY-MM-DD'), i.completed_at, i.score_pct, i.summary, i.created_at
		FROM inspections i
		JOIN locations l ON l.id = i.location_id
		JOIN checklist_templates t ON t.id = i.template_id
		WHERE i.id = $1`, id).Scan(
		&ins.ID, &ins.Code, &ins.LocationID, &ins.LocationName, &ins.TemplateID, &ins.TemplateName,
		&ins.InspectionType, &ins.ScheduleReason, &ins.Status, &ins.Inspector, &ins.ScheduledDate, &ins.CompletedAt,
		&ins.ScorePct, &ins.Summary, &ins.CreatedAt)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo,
		       result, measured_value, scanned_code, notes, photo_urls, updated_at
		FROM inspection_items WHERE inspection_id = $1 ORDER BY item_key`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it domain.InspectionItem
		var photosRaw []byte
		if err := rows.Scan(&it.ID, &it.InspectionID, &it.ItemKey, &it.Category, &it.Title, &it.Target, &it.Method,
			&it.PassCriteria, &it.RequirePhoto, &it.Result, &it.MeasuredValue, &it.ScannedCode, &it.Notes, &photosRaw, &it.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(photosRaw, &it.PhotoURLs)
		ins.TotalCount++
		if it.Result == "pass" {
			ins.PassCount++
		} else if it.Result == "fail" {
			ins.FailCount++
		}
		ins.Items = append(ins.Items, it)
	}
	return &ins, rows.Err()
}

func (s *PGStore) CreateInspection(ctx context.Context, ins *domain.Inspection) error {
	var rawItems []byte
	var tplCat string
	if err := s.Pool.QueryRow(ctx, `SELECT category, items FROM checklist_templates WHERE id = $1`, ins.TemplateID).Scan(&tplCat, &rawItems); err != nil {
		return fmt.Errorf("load checklist template: %w", err)
	}
	var specs []domain.ChecklistItemSpec
	_ = json.Unmarshal(rawItems, &specs)

	if ins.Code == "" {
		ins.Code = fmt.Sprintf("INS-%s-%04d", time.Now().Format("20060102"), time.Now().Unix()%10000)
	}
	if ins.ScheduledDate == "" {
		ins.ScheduledDate = time.Now().Format("2006-01-02")
	}
	if err := s.Pool.QueryRow(ctx, `
		INSERT INTO inspections (code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, summary)
		VALUES ($1,$2,$3,$4,COALESCE(NULLIF($5,''),'routine'),'in_progress',$6,$7::date,$8) RETURNING id, created_at`,
		ins.Code, ins.LocationID, ins.TemplateID, ins.InspectionType, ins.ScheduleReason, ins.Inspector, ins.ScheduledDate, ins.Summary,
	).Scan(&ins.ID, &ins.CreatedAt); err != nil {
		return err
	}
	for _, sp := range specs {
		cat := sp.Category
		if cat == "" {
			cat = tplCat
		}
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO inspection_items (inspection_id, item_key, category, title, target, method, pass_criteria, require_photo)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			ins.ID, sp.Key, cat, sp.Title, sp.Target, sp.Method, sp.PassCriteria, sp.RequirePhoto)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *PGStore) UpdateInspectionItem(ctx context.Context, itemID string, result, measured, scanned, notes string, photoURLs []string) error {
	var photosJSON []byte
	if photoURLs != nil {
		photosJSON, _ = json.Marshal(photoURLs)
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE inspection_items
		SET result = COALESCE(NULLIF($2,''), result),
		    measured_value = COALESCE($3, measured_value),
		    scanned_code = COALESCE($4, scanned_code),
		    notes = COALESCE($5, notes),
		    photo_urls = COALESCE($6::jsonb, photo_urls),
		    updated_at = now()
		WHERE id = $1`, itemID, result, measured, scanned, notes, photosJSON)
	return err
}

func (s *PGStore) CompleteInspection(ctx context.Context, id, summary string) (float64, error) {
	var passCnt, totalApplicable int
	_ = s.Pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE result = 'pass'),
			count(*) FILTER (WHERE result IN ('pass','fail'))
		FROM inspection_items WHERE inspection_id = $1`, id).Scan(&passCnt, &totalApplicable)
	score := 100.0
	if totalApplicable > 0 {
		score = math.Round((float64(passCnt)/float64(totalApplicable))*1000) / 10
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE inspections SET status = 'completed', completed_at = now(), score_pct = $2, summary = COALESCE(NULLIF($3,''), summary)
		WHERE id = $1`, id, score, summary)
	return score, err
}

// --- Rectifications (Scoped by vendor & location!) ---

func (s *PGStore) ListRectifications(ctx context.Context, status, locationID, vendorID string, allowedLocations []string) ([]domain.Rectification, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.code, r.location_id, l.name, r.inspection_id, r.inspection_item_id, r.device_id, COALESCE(d.name,''),
		       r.title, r.description, r.impact_scope, r.risk_level, r.owner_name, r.vendor_id, COALESCE(v.name,''),
		       to_char(r.due_date,'YYYY-MM-DD'), (r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date),
		       r.verify_criteria, r.status, r.fix_notes, r.fix_evidence_urls, r.submitted_by, r.submitted_at,
		       r.verified_by, r.verified_at, r.verify_notes, r.escalated_to_hq, r.created_by, r.created_at
		FROM rectifications r
		JOIN locations l ON l.id = r.location_id
		LEFT JOIN devices d ON d.id = r.device_id
		LEFT JOIN vendors v ON v.id = r.vendor_id
		WHERE ($1 = '' OR ($1 = 'overdue' AND r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date) OR r.status = $1)
		  AND ($2 = '' OR r.location_id::text = $2)
		  AND ($3 = '' OR r.vendor_id::text = $3)
		ORDER BY (r.status <> 'verified' AND r.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date) DESC, r.due_date ASC`, status, locationID, vendorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	scopeSet := make(map[string]bool, len(allowedLocations))
	for _, id := range allowedLocations {
		scopeSet[id] = true
	}
	var out []domain.Rectification
	for rows.Next() {
		var r domain.Rectification
		var evRaw []byte
		if err := rows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.InspectionID, &r.InspectionItemID,
			&r.DeviceID, &r.DeviceName, &r.Title, &r.Description, &r.ImpactScope, &r.RiskLevel, &r.OwnerName,
			&r.VendorID, &r.VendorName, &r.DueDate, &r.IsOverdue, &r.VerifyCriteria, &r.Status, &r.FixNotes, &evRaw,
			&r.SubmittedBy, &r.SubmittedAt, &r.VerifiedBy, &r.VerifiedAt, &r.VerifyNotes, &r.EscalatedToHQ, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		if len(scopeSet) > 0 && !scopeSet[r.LocationID] {
			continue
		}
		_ = json.Unmarshal(evRaw, &r.FixEvidenceURLs)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateRectification(ctx context.Context, r *domain.Rectification) error {
	if r.Code == "" {
		r.Code = fmt.Sprintf("REC-%s-%04d", time.Now().Format("20060102"), time.Now().Unix()%10000)
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, escalated_to_hq, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::date,$13,$14,$15) RETURNING id, created_at`,
		r.Code, r.LocationID, r.InspectionID, r.InspectionItemID, r.DeviceID, r.Title, r.Description,
		r.ImpactScope, r.RiskLevel, r.OwnerName, r.VendorID, r.DueDate, r.VerifyCriteria, r.EscalatedToHQ, r.CreatedBy,
	).Scan(&r.ID, &r.CreatedAt)
}

func (s *PGStore) SubmitRectification(ctx context.Context, id, actor, vendorGuard, notes string, evidenceURLs []string) error {
	evJSON, _ := json.Marshal(evidenceURLs)
	tag, err := s.Pool.Exec(ctx, `
		UPDATE rectifications
		SET status = 'submitted', fix_notes = $2, fix_evidence_urls = COALESCE($3::jsonb, fix_evidence_urls),
		    submitted_by = $4, submitted_at = now(), updated_at = now()
		WHERE id = $1 AND ($5 = '' OR vendor_id::text = $5)`, id, notes, evJSON, actor, vendorGuard)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rectification not found or forbidden")
	}
	return nil
}

func (s *PGStore) VerifyRectification(ctx context.Context, id, actor, decision, notes string) error {
	if decision != "verified" && decision != "rejected" {
		return fmt.Errorf("decision must be verified or rejected")
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE rectifications
		SET status = $2, verified_by = $3, verified_at = now(), verify_notes = $4, updated_at = now()
		WHERE id = $1`, id, decision, actor, notes)
	return err
}

// --- Incidents & Cross-Workplace Similar-Cause Search ---

func (s *PGStore) ListIncidents(ctx context.Context, category, carrier, deviceModel, vendorID string) ([]domain.Incident, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT inc.id, inc.code, inc.location_id, l.name, inc.device_id, COALESCE(d.name,''), inc.circuit_id,
		       inc.vendor_id, COALESCE(v.name,''), inc.related_event_id, inc.title, inc.severity, inc.category,
		       inc.carrier, inc.device_model, inc.affected_workstations, inc.started_at, inc.recovered_at,
		       inc.downtime_minutes, inc.root_cause, inc.action_items, inc.hq_coordination_note, inc.created_by, inc.created_at
		FROM incidents inc
		JOIN locations l ON l.id = inc.location_id
		LEFT JOIN devices d ON d.id = inc.device_id
		LEFT JOIN vendors v ON v.id = inc.vendor_id
		WHERE ($1 = '' OR inc.category = $1)
		  AND ($2 = '' OR inc.carrier ILIKE '%' || $2 || '%')
		  AND ($3 = '' OR inc.device_model ILIKE '%' || $3 || '%')
		  AND ($4 = '' OR inc.vendor_id::text = $4)
		ORDER BY inc.started_at DESC`, category, carrier, deviceModel, vendorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Incident
	for rows.Next() {
		var inc domain.Incident
		if err := rows.Scan(&inc.ID, &inc.Code, &inc.LocationID, &inc.LocationName, &inc.DeviceID, &inc.DeviceName,
			&inc.CircuitID, &inc.VendorID, &inc.VendorName, &inc.RelatedEventID, &inc.Title, &inc.Severity, &inc.Category,
			&inc.Carrier, &inc.DeviceModel, &inc.AffectedWorkstations, &inc.StartedAt, &inc.RecoveredAt,
			&inc.DowntimeMinutes, &inc.RootCause, &inc.ActionItems, &inc.HQCoordinationNote, &inc.CreatedBy, &inc.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateIncident(ctx context.Context, inc *domain.Incident) error {
	if inc.Code == "" {
		inc.Code = fmt.Sprintf("INC-%s-%04d", time.Now().Format("20060102"), time.Now().Unix()%10000)
	}
	if inc.StartedAt.IsZero() {
		inc.StartedAt = time.Now()
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO incidents (code, location_id, device_id, circuit_id, vendor_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) RETURNING id, created_at`,
		inc.Code, inc.LocationID, inc.DeviceID, inc.CircuitID, inc.VendorID, inc.RelatedEventID, inc.Title,
		inc.Severity, inc.Category, inc.Carrier, inc.DeviceModel, inc.AffectedWorkstations, inc.StartedAt,
		inc.RecoveredAt, inc.DowntimeMinutes, inc.RootCause, inc.ActionItems, inc.HQCoordinationNote, inc.CreatedBy,
	).Scan(&inc.ID, &inc.CreatedAt)
}

// --- Attachments ---

func (s *PGStore) InsertAttachment(ctx context.Context, a *domain.Attachment) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO attachments (file_name, content_type, size_bytes, storage_path, uploaded_by)
		VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at`,
		a.FileName, a.ContentType, a.SizeBytes, a.StoragePath, a.UploadedBy).Scan(&a.ID, &a.CreatedAt)
}

func (s *PGStore) GetAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	var a domain.Attachment
	err := s.Pool.QueryRow(ctx, `
		SELECT id, file_name, content_type, size_bytes, storage_path, uploaded_by, created_at
		FROM attachments WHERE id = $1`, id).Scan(&a.ID, &a.FileName, &a.ContentType, &a.SizeBytes, &a.StoragePath, &a.UploadedBy, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// --- Monthly Report Generator ---

func (s *PGStore) BuildMonthlyReport(ctx context.Context, month string) (*domain.MonthlyReport, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	ov, err := s.BuildGovernanceOverview(ctx, false, nil)
	if err != nil {
		return nil, err
	}
	insps, _ := s.ListInspections(ctx, "")
	overdue, _ := s.ListRectifications(ctx, "overdue", "", "", nil)
	incs, _ := s.ListIncidents(ctx, "", "", "", "")

	rep := &domain.MonthlyReport{
		Month:                 month,
		GeneratedAt:           time.Now(),
		RollingCoveragePct:    ov.RollingCoveragePct,
		CompletedInspections:  insps,
		OverdueRectifications: overdue,
		RecentIncidents:       incs,
	}
	for _, r := range overdue {
		if r.EscalatedToHQ || r.RiskLevel == "critical" {
			rep.HQEscalations = append(rep.HQEscalations, fmt.Sprintf("[%s] %s（%s，截止 %s，责任方：%s）", r.Code, r.Title, r.LocationName, r.DueDate, r.OwnerName))
		}
	}
	for _, inc := range incs {
		if inc.HQCoordinationNote != "" {
			rep.HQEscalations = append(rep.HQEscalations, fmt.Sprintf("[%s] %s：%s", inc.Code, inc.LocationName, inc.HQCoordinationNote))
		}
	}
	rep.Markdown = RenderMonthlyReportMarkdown(rep)
	return rep, nil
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

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

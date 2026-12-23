package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

func DefaultRiskWeights() domain.RiskWeightsConfig {
	return domain.RiskWeightsConfig{
		Overdue:       25,
		HighRisk:      15,
		Incident:      12,
		Stale90d:      20,
		Stale60d:      10,
		SingleCircuit: 10,
		Renovated:     18,
	}
}

// CalculateWorkplaceRiskScore computes a deterministic 0-100 risk score using default weights.
func CalculateWorkplaceRiskScore(overdueRects, openHighRects, incidents90d, daysSinceInspect int, hasDualCircuits bool) (int, string, string) {
	return CalculateWorkplaceRiskScoreWithWeights(overdueRects, openHighRects, incidents90d, daysSinceInspect, hasDualCircuits, false, DefaultRiskWeights())
}

// CalculateWorkplaceRiskScoreWithWeights computes a 0-100 risk score with configurable weights & renovation signal.
func CalculateWorkplaceRiskScoreWithWeights(
	overdueRects, openHighRects, incidents90d, daysSinceInspect int,
	hasDualCircuits, isRenovated bool,
	w domain.RiskWeightsConfig,
) (int, string, string) {
	score := overdueRects*w.Overdue + openHighRects*w.HighRisk + incidents90d*w.Incident
	if daysSinceInspect >= 90 {
		score += w.Stale90d
	} else if daysSinceInspect >= 60 {
		score += w.Stale60d
	} else if daysSinceInspect > 30 {
		score += int(math.Min(15, float64(daysSinceInspect-30)*0.4))
	}
	if !hasDualCircuits {
		score += w.SingleCircuit
	}
	if isRenovated {
		score += w.Renovated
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
	case isRenovated:
		tier = "high"
		rec = "本月验收（刚完成改造/新开场）"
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

// RunAccessAudit compares active door access badge holders (by employee ID or name) against departed staff.
func RunAccessAudit(badgeLines, departedLines []string) domain.AccessAuditResult {
	depTokens := make(map[string]bool)
	depCount := 0
	for _, raw := range departedLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		depCount++
		// Support "E1001, 李四" or "E1001 李四" or "李四"
		for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			tok := strings.ToLower(strings.TrimSpace(part))
			if tok != "" {
				depTokens[tok] = true
			}
		}
	}
	res := domain.AccessAuditResult{TotalDeparted: depCount}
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
		empID := ""
		if len(parts) > 2 {
			empID = strings.TrimSpace(parts[2])
		}
		matched := false
		// Prefer exact Employee ID match when provided, fallback to name/token match
		if empID != "" && depTokens[strings.ToLower(empID)] {
			matched = true
		} else {
			for _, tok := range strings.Fields(holder) {
				if depTokens[strings.ToLower(tok)] {
					matched = true
					break
				}
			}
		}
		if matched {
			label := holder
			if empID != "" {
				label = fmt.Sprintf("%s (%s)", holder, empID)
			}
			res.Violations = append(res.Violations, domain.AccessAuditMatch{
				BadgeHolder: label,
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

// ExpandLocationScopes expands site/building/floor IDs downward to include all descendant rooms and enclosing site IDs.
func (s *PGStore) ExpandLocationScopes(ctx context.Context, rawIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if len(rawIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		WITH RECURSIVE tree AS (
			SELECT id, parent_id FROM locations WHERE id::text = ANY($1)
			UNION ALL
			SELECT l.id, l.parent_id FROM locations l JOIN tree t ON l.parent_id = t.id
		)
		SELECT id::text FROM tree`, rawIDs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			out[id] = true
		}
	}
	// Also include enclosing site parent if user was directly assigned a child room
	pRows, err := s.Pool.Query(ctx, `
		WITH RECURSIVE up AS (
			SELECT id, parent_id, type FROM locations WHERE id::text = ANY($1)
			UNION ALL
			SELECT l.id, l.parent_id, l.type FROM locations l JOIN up u ON l.id = u.parent_id
		)
		SELECT id::text FROM up WHERE type = 'site'`, rawIDs)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var sid string
			if pRows.Scan(&sid) == nil && sid != "" {
				out[sid] = true
			}
		}
	}
	return out, rows.Err()
}

// VendorGovernanceLocations returns all room & enclosing site IDs where the vendor has rectifications or circuits.
func (s *PGStore) VendorGovernanceLocations(ctx context.Context, vendorID string) (map[string]bool, error) {
	out := make(map[string]bool)
	if vendorID == "" {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT location_id::text FROM rectifications WHERE vendor_id = $1
		UNION
		SELECT DISTINCT location_id::text FROM circuits WHERE vendor_id = $1`, vendorID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var seeds []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			seeds = append(seeds, id)
		}
	}
	if len(seeds) == 0 {
		return out, rows.Err()
	}
	return s.ExpandLocationScopes(ctx, seeds)
}

func (s *PGStore) GetGovernanceRiskWeights(ctx context.Context) domain.RiskWeightsConfig {
	w := DefaultRiskWeights()
	var raw []byte
	if err := s.Pool.QueryRow(ctx, `SELECT risk_weights FROM governance_settings WHERE id = 'default'`).Scan(&raw); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &w)
	}
	return w
}

func (s *PGStore) SaveGovernanceRiskWeights(ctx context.Context, actor string, w domain.RiskWeightsConfig) error {
	raw, _ := json.Marshal(w)
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO governance_settings (id, risk_weights, updated_by, updated_at)
		VALUES ('default', $1, $2, now())
		ON CONFLICT (id) DO UPDATE SET risk_weights = EXCLUDED.risk_weights, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		raw, actor)
	return err
}

func (s *PGStore) BuildGovernanceOverview(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter) (*domain.GovernanceOverview, error) {
	weights := s.GetGovernanceRiskWeights(ctx)

	// Aggregate rooms cleanly by enclosing 'site' (职场) when present using single-pass CTEs
	rows, err := s.Pool.Query(ctx, `
		WITH RECURSIVE anc AS (
			SELECT id AS leaf_id, id, parent_id, type, code, name, is_recently_renovated, site_event_type
			FROM locations WHERE type = 'room'
			UNION ALL
			SELECT a.leaf_id, p.id, p.parent_id, p.type, p.code, p.name, p.is_recently_renovated, p.site_event_type
			FROM locations p JOIN anc a ON p.id = a.parent_id
		),
		room_ctx AS (
			SELECT
				r.id AS room_id,
				r.code AS room_code,
				r.name AS room_name,
				COALESCE((SELECT a.id FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site' LIMIT 1), r.id) AS gov_id,
				COALESCE((SELECT a.code FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site' LIMIT 1), r.code) AS gov_code,
				COALESCE((SELECT a.name FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site' LIMIT 1), r.name) AS gov_name,
				COALESCE((SELECT a.type FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site' LIMIT 1), 'room') AS gov_type,
				COALESCE((SELECT a.name FROM anc a WHERE a.leaf_id = r.id AND a.type = 'city' LIMIT 1), '未知城市') AS city_name,
				(r.is_recently_renovated OR COALESCE((SELECT bool_or(a.is_recently_renovated) FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site'), false)) AS is_renovated,
				COALESCE(NULLIF((SELECT a.site_event_type FROM anc a WHERE a.leaf_id = r.id AND a.type = 'site' LIMIT 1), ''), r.site_event_type) AS event_type
			FROM locations r
			WHERE r.type = 'room'
		),
		site_agg AS (
			SELECT
				rc.gov_id,
				MIN(rc.room_id::text) AS primary_room_id,
				rc.gov_type,
				COUNT(DISTINCT rc.room_id) AS room_count,
				MAX(rc.city_name) AS city_name,
				rc.gov_code,
				rc.gov_name,
				bool_or(rc.is_renovated) AS is_renovated,
				MAX(rc.event_type) AS event_type,
				array_agg(rc.room_id::text) AS child_room_ids
			FROM room_ctx rc
			GROUP BY rc.gov_id, rc.gov_type, rc.gov_code, rc.gov_name
		),
		gov_loc_map AS (
			SELECT DISTINCT gov_id, loc_id FROM (
				SELECT gov_id, gov_id AS loc_id FROM site_agg
				UNION ALL
				SELECT gov_id, room_id AS loc_id FROM room_ctx
			) u
		),
		rack_agg AS (
			SELECT m.gov_id, count(*) AS cnt FROM racks rk JOIN gov_loc_map m ON m.loc_id = rk.room_id GROUP BY m.gov_id
		),
		dev_agg AS (
			SELECT m.gov_id, count(*) AS cnt FROM devices d JOIN gov_loc_map m ON m.loc_id = d.room_id GROUP BY m.gov_id
		),
		rect_agg AS (
			SELECT m.gov_id,
				count(*) FILTER (WHERE rt.status <> 'verified') AS open_cnt,
				count(*) FILTER (WHERE rt.status <> 'verified' AND rt.due_date < (now() AT TIME ZONE 'Asia/Shanghai')::date) AS overdue_cnt,
				count(*) FILTER (WHERE rt.status <> 'verified' AND rt.risk_level IN ('high','critical')) AS high_cnt
			FROM rectifications rt JOIN gov_loc_map m ON m.loc_id = rt.location_id
			GROUP BY m.gov_id
		),
		inc_agg AS (
			SELECT m.gov_id, count(*) AS cnt
			FROM incidents inc JOIN gov_loc_map m ON m.loc_id = inc.location_id
			WHERE inc.started_at > now() - interval '90 days'
			GROUP BY m.gov_id
		),
		insp_agg AS (
			SELECT m.gov_id, max(ins.completed_at) AS last_at
			FROM inspections ins JOIN gov_loc_map m ON m.loc_id = ins.location_id
			WHERE ins.status = 'completed'
			GROUP BY m.gov_id
		),
		cir_agg AS (
			SELECT m.gov_id, count(*) >= 2 AS has_dual
			FROM circuits cir JOIN gov_loc_map m ON m.loc_id = cir.location_id
			WHERE cir.status = 'active'
			GROUP BY m.gov_id
		)
		SELECT
			sa.gov_id::text,
			sa.primary_room_id,
			sa.gov_type,
			sa.room_count,
			sa.city_name,
			sa.gov_code,
			sa.gov_name,
			sa.is_renovated,
			sa.event_type,
			COALESCE(rk.cnt, 0),
			COALESCE(dv.cnt, 0),
			COALESCE(rt.open_cnt, 0),
			COALESCE(rt.overdue_cnt, 0),
			COALESCE(rt.high_cnt, 0),
			COALESCE(inc.cnt, 0),
			ins.last_at,
			COALESCE(cir.has_dual, false),
			sa.child_room_ids
		FROM site_agg sa
		LEFT JOIN rack_agg rk ON rk.gov_id = sa.gov_id
		LEFT JOIN dev_agg dv ON dv.gov_id = sa.gov_id
		LEFT JOIN rect_agg rt ON rt.gov_id = sa.gov_id
		LEFT JOIN inc_agg inc ON inc.gov_id = sa.gov_id
		LEFT JOIN insp_agg ins ON ins.gov_id = sa.gov_id
		LEFT JOIN cir_agg cir ON cir.gov_id = sa.gov_id
		ORDER BY sa.gov_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ov := &domain.GovernanceOverview{TelemetryEnabled: telemetryEnabled, Workplaces: make([]domain.WorkplaceRiskSummary, 0)}
	covered90d := 0
	for rows.Next() {
		var ws domain.WorkplaceRiskSummary
		var openHigh int
		var lastInsp *time.Time
		var childRoomIDs []string
		if err := rows.Scan(
			&ws.LocationID, &ws.PrimaryRoomID, &ws.LocationType, &ws.RoomCount,
			&ws.CityName, &ws.Code, &ws.Name, &ws.IsRecentlyRenovated, &ws.SiteEventType,
			&ws.RackCount, &ws.DeviceCount,
			&ws.OpenRectifications, &ws.OverdueCount, &openHigh,
			&ws.Incidents90d, &lastInsp, &ws.HasDualCircuits, &childRoomIDs,
		); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			matched := scope.AllowsLocation(ws.LocationID)
			if !matched {
				for _, rid := range childRoomIDs {
					if scope.AllowsLocation(rid) {
						matched = true
						ws.PrimaryRoomID = rid
						break
					}
				}
			}
			if !matched {
				continue
			}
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

		ws.RiskScore, ws.RiskTier, ws.ScheduleRecommendation = CalculateWorkplaceRiskScoreWithWeights(
			ws.OverdueCount, openHigh, ws.Incidents90d, ws.DaysSinceInspect, ws.HasDualCircuits, ws.IsRecentlyRenovated, weights,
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

	// Count pending_verify within caller's scope
	pvRows, err := s.Pool.Query(ctx, `SELECT location_id::text, COALESCE(vendor_id::text,'') FROM rectifications WHERE status = 'submitted'`)
	if err == nil {
		for pvRows.Next() {
			var lid, vid string
			if pvRows.Scan(&lid, &vid) == nil {
				if scope != nil && scope.Restricted {
					if scope.VendorID != "" && vid != scope.VendorID {
						continue
					}
					if !scope.AllowsLocation(lid) && !(scope.VendorID != "" && vid == scope.VendorID) {
						continue
					}
				}
				ov.PendingVerifyCount++
			}
		}
		pvRows.Close()
	}

	sort.Slice(ov.Workplaces, func(i, j int) bool {
		return ov.Workplaces[i].RiskScore > ov.Workplaces[j].RiskScore
	})
	return ov, rows.Err()
}

// --- Vendors ---

func (s *PGStore) ListVendors(ctx context.Context, scope *domain.ScopeFilter) ([]domain.Vendor, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at FROM vendors ORDER BY service_type, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var allowedVendorIDs map[string]bool
	if scope != nil && scope.Restricted {
		allowedVendorIDs = make(map[string]bool)
		if scope.VendorID != "" {
			allowedVendorIDs[scope.VendorID] = true
		} else {
			locKeys := make([]string, 0, len(scope.Locations))
			for k := range scope.Locations {
				locKeys = append(locKeys, k)
			}
			vRows, _ := s.Pool.Query(ctx, `
				SELECT DISTINCT vendor_id::text FROM rectifications WHERE vendor_id IS NOT NULL AND location_id::text = ANY($1)
				UNION
				SELECT DISTINCT vendor_id::text FROM circuits WHERE vendor_id IS NOT NULL AND location_id::text = ANY($1)`, locKeys)
			if vRows != nil {
				for vRows.Next() {
					var vid string
					if vRows.Scan(&vid) == nil {
						allowedVendorIDs[vid] = true
					}
				}
				vRows.Close()
			}
		}
	}

	out := make([]domain.Vendor, 0)
	for rows.Next() {
		var v domain.Vendor
		var raw []byte
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.ServiceType, &v.ContactName, &v.ContactPhone, &v.SLAHours, &raw, &v.CreatedAt); err != nil {
			return nil, err
		}
		if allowedVendorIDs != nil && !allowedVendorIDs[v.ID] {
			continue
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

func (s *PGStore) ListCircuits(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.Circuit, error) {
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
	out := make([]domain.Circuit, 0)
	for rows.Next() {
		var c domain.Circuit
		var raw []byte
		if err := rows.Scan(&c.ID, &c.LocationID, &c.LocationName, &c.VendorID, &c.VendorName, &c.Carrier, &c.CircuitCode, &c.Role,
			&c.BandwidthMbps, &c.GatewayDeviceID, &c.GatewayDeviceName, &c.GatewayInterface,
			&c.ContractExpire, &c.LastFailoverSec, &c.LastFailoverTested, &c.Status, &raw); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if c.VendorID == nil || *c.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(c.LocationID) {
				continue
			}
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

func (s *PGStore) ListZones(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.WorkplaceZone, error) {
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
	out := make([]domain.WorkplaceZone, 0)
	for rows.Next() {
		var z domain.WorkplaceZone
		var raw []byte
		if err := rows.Scan(&z.ID, &z.LocationID, &z.LocationName, &z.Name, &z.WorkstationCount,
			&z.UPSDeviceID, &z.UPSDeviceName, &z.TargetRuntimeMin, &z.ActualRuntimeMin, &raw); err != nil {
			return nil, err
		}
		if !scope.AllowsLocation(z.LocationID) {
			continue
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

// ParseCircuitRecords normalizes 2D tabular rows (CSV or Excel) into CircuitImportRow records.
func ParseCircuitRecords(records [][]string) ([]CircuitImportRow, []string) {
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

// ParseCircuitsCSV parses CSV lines: location_code,carrier,circuit_code,role,bandwidth_mbps,status,last_failover_sec
func ParseCircuitsCSV(raw string) ([]CircuitImportRow, []string) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(raw)))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, []string{"CSV 解析失败: " + err.Error()}
	}
	return ParseCircuitRecords(records)
}

// ImportCircuitRows upserts parsed circuit rows against PostgreSQL rooms matched by location code.
func (s *PGStore) ImportCircuitRows(ctx context.Context, parsed []CircuitImportRow, errs []string) (int, []string, error) {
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

// ImportCircuitsCSV batch-upserts carrier circuits and external failover telemetry into PostgreSQL.
func (s *PGStore) ImportCircuitsCSV(ctx context.Context, rawCSV string) (int, []string, error) {
	parsed, errs := ParseCircuitsCSV(rawCSV)
	return s.ImportCircuitRows(ctx, parsed, errs)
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

func (s *PGStore) ListInspections(ctx context.Context, locationID string, scope *domain.ScopeFilter) ([]domain.Inspection, error) {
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
	out := make([]domain.Inspection, 0)
	for rows.Next() {
		var ins domain.Inspection
		if err := rows.Scan(&ins.ID, &ins.Code, &ins.LocationID, &ins.LocationName, &ins.TemplateID, &ins.TemplateName,
			&ins.InspectionType, &ins.ScheduleReason, &ins.Status, &ins.Inspector, &ins.ScheduledDate, &ins.CompletedAt,
			&ins.ScorePct, &ins.Summary, &ins.CreatedAt, &ins.PassCount, &ins.FailCount, &ins.TotalCount); err != nil {
			return nil, err
		}
		if !scope.AllowsLocation(ins.LocationID) {
			continue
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

func (s *PGStore) nextSeqCode(ctx context.Context, prefix, seqName string) string {
	var seq int64
	if err := s.Pool.QueryRow(ctx, "SELECT nextval('"+seqName+"')").Scan(&seq); err == nil && seq > 0 {
		return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102"), seq)
	}
	return fmt.Sprintf("%s-%s-%06d", prefix, time.Now().Format("20060102"), time.Now().UnixNano()%1000000)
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
		ins.Code = s.nextSeqCode(ctx, "INS", "seq_inspection_code")
	}
	if ins.ScheduledDate == "" {
		ins.ScheduledDate = time.Now().Format("2006-01-02")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, `
		INSERT INTO inspections (code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, summary)
		VALUES ($1,$2,$3,$4,COALESCE(NULLIF($5,''),'routine'),'in_progress',$6,$7::date,$8) RETURNING id, created_at`,
		ins.Code, ins.LocationID, ins.TemplateID, ins.InspectionType, ins.ScheduleReason, ins.Inspector, ins.ScheduledDate, ins.Summary,
	).Scan(&ins.ID, &ins.CreatedAt); err != nil {
		return err
	}
	if len(specs) > 0 {
		itemBatch := &pgx.Batch{}
		for _, sp := range specs {
			cat := sp.Category
			if cat == "" {
				cat = tplCat
			}
			itemBatch.Queue(`
				INSERT INTO inspection_items (inspection_id, item_key, category, title, target, method, pass_criteria, require_photo)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				ins.ID, sp.Key, cat, sp.Title, sp.Target, sp.Method, sp.PassCriteria, sp.RequirePhoto)
		}
		br := tx.SendBatch(ctx, itemBatch)
		for range specs {
			if _, execErr := br.Exec(); execErr != nil {
				_ = br.Close()
				return execErr
			}
		}
		_ = br.Close()
	}
	return tx.Commit(ctx)
}

// UpdateInspectionItem enforces parent inspection FOR SHARE lock against concurrent CompleteInspection,
// prevents cross-inspection IDOR, and uses pointer fields so omitted inputs preserve existing values.
func (s *PGStore) UpdateInspectionItem(ctx context.Context, inspectionID, itemID string, patch domain.InspectionItemPatch) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var parentStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM inspections WHERE id = $1 FOR SHARE`, inspectionID).Scan(&parentStatus); err != nil {
		return fmt.Errorf("inspection not found")
	}
	if parentStatus == "completed" {
		return fmt.Errorf("forbidden: 飞检单已完成归档，现场检查项已锁定不可篡改")
	}
	var photosJSON []byte
	if patch.PhotoURLs != nil {
		photosJSON, _ = json.Marshal(*patch.PhotoURLs)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE inspection_items
		SET result = COALESCE(NULLIF($3,''), result),
		    measured_value = COALESCE($4, measured_value),
		    scanned_code = COALESCE($5, scanned_code),
		    notes = COALESCE($6, notes),
		    photo_urls = COALESCE($7::jsonb, photo_urls),
		    updated_at = now()
		WHERE id = $1 AND inspection_id = $2`,
		itemID, inspectionID, patch.Result, patch.MeasuredValue, patch.ScannedCode, patch.Notes, photosJSON)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("inspection item not found in this inspection")
	}
	return tx.Commit(ctx)
}

// CompleteInspection enforces completion preconditions (no pending items; required photos present),
// calculates score, marks inspection completed, and automatically opens draft rectifications for failed items.
func (s *PGStore) CompleteInspection(ctx context.Context, id, actor, summary string) (float64, int, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locID, curStatus, inspCode string
	if err := tx.QueryRow(ctx, `SELECT location_id::text, status, code FROM inspections WHERE id = $1 FOR UPDATE`, id).Scan(&locID, &curStatus, &inspCode); err != nil {
		return 0, 0, fmt.Errorf("inspection not found")
	}
	if curStatus == "completed" {
		return 0, 0, fmt.Errorf("飞检单已完成，不可重复提交")
	}

	var pendingCnt, missingPhotoCnt, passCnt, totalApplicable int
	if err := tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE result = 'pending'),
			count(*) FILTER (WHERE require_photo = true AND result IN ('pass','fail') AND jsonb_array_length(photo_urls) = 0),
			count(*) FILTER (WHERE result = 'pass'),
			count(*) FILTER (WHERE result IN ('pass','fail'))
		FROM inspection_items WHERE inspection_id = $1`, id).Scan(&pendingCnt, &missingPhotoCnt, &passCnt, &totalApplicable); err != nil {
		return 0, 0, err
	}
	if pendingCnt > 0 {
		return 0, 0, fmt.Errorf("仍有 %d 项处于待检查状态，无法完成归档", pendingCnt)
	}
	if missingPhotoCnt > 0 {
		return 0, 0, fmt.Errorf("仍有 %d 项必拍核验项尚未上传现场照片证据", missingPhotoCnt)
	}

	score := 100.0
	if totalApplicable > 0 {
		score = math.Round((float64(passCnt)/float64(totalApplicable))*1000) / 10
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inspections SET status = 'completed', completed_at = now(), score_pct = $2, summary = COALESCE(NULLIF($3,''), summary)
		WHERE id = $1`, id, score, summary); err != nil {
		return 0, 0, err
	}

	// Backend-guaranteed auto creation of draft rectifications for failed inspection items
	fRows, err := tx.Query(ctx, `
		SELECT ii.id::text, ii.title, ii.target, ii.pass_criteria, ii.notes, ii.measured_value
		FROM inspection_items ii
		WHERE ii.inspection_id = $1 AND ii.result = 'fail'
		  AND NOT EXISTS (SELECT 1 FROM rectifications r WHERE r.inspection_item_id = ii.id)`, id)
	if err != nil {
		return 0, 0, err
	}
	type failRow struct{ id, title, target, criteria, notes, measured string }
	var fails []failRow
	for fRows.Next() {
		var fr failRow
		if fRows.Scan(&fr.id, &fr.title, &fr.target, &fr.criteria, &fr.notes, &fr.measured) == nil {
			fails = append(fails, fr)
		}
	}
	fRows.Close()

	dueDate := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	autoRects := 0
	for _, fr := range fails {
		var seq int64
		_ = tx.QueryRow(ctx, `SELECT nextval('seq_rectification_code')`).Scan(&seq)
		recCode := fmt.Sprintf("REC-%s-%04d", time.Now().Format("20060102"), seq)
		desc := strings.TrimSpace(fmt.Sprintf("[%s] %s · 实测: %s · %s", inspCode, fr.target, fr.measured, fr.notes))
		var recID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, title, description, impact_scope, risk_level, owner_name, due_date, verify_criteria, status, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,'high',$8,$9::date,$10,'open',$8) RETURNING id::text`,
			recCode, locID, id, fr.id, fr.title+"（飞检不合格待整改）", desc, fr.target, actor, dueDate, fr.criteria).Scan(&recID); err == nil {
			_, _ = tx.Exec(ctx, `
				INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
				VALUES ($1,'','open',$2,$3)`, recID, actor, "飞检归档自动生成整改单")
			autoRects++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return score, autoRects, nil
}

// --- Rectifications (Scoped by vendor & location!) ---

func (s *PGStore) GetRectificationScope(ctx context.Context, id string) (locationID, vendorID string, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT location_id::text, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1`, id).Scan(&locationID, &vendorID)
	return
}

func (s *PGStore) ListRectifications(ctx context.Context, status, locationID, vendorID string, scope *domain.ScopeFilter) ([]domain.Rectification, error) {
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
	out := make([]domain.Rectification, 0)
	rectIdx := make(map[string]int)
	for rows.Next() {
		var r domain.Rectification
		var evRaw []byte
		if err := rows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.InspectionID, &r.InspectionItemID,
			&r.DeviceID, &r.DeviceName, &r.Title, &r.Description, &r.ImpactScope, &r.RiskLevel, &r.OwnerName,
			&r.VendorID, &r.VendorName, &r.DueDate, &r.IsOverdue, &r.VerifyCriteria, &r.Status, &r.FixNotes, &evRaw,
			&r.SubmittedBy, &r.SubmittedAt, &r.VerifiedBy, &r.VerifiedAt, &r.VerifyNotes, &r.EscalatedToHQ, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if r.VendorID == nil || *r.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(r.LocationID) {
				continue
			}
		}
		_ = json.Unmarshal(evRaw, &r.FixEvidenceURLs)
		rectIdx[r.ID] = len(out)
		out = append(out, r)
	}
	if len(out) > 0 {
		ids := make([]string, len(out))
		for i, r := range out {
			ids[i] = r.ID
		}
		tRows, tErr := s.Pool.Query(ctx, `
			SELECT id::text, rectification_id::text, from_status, to_status, actor, notes, evidence_urls, created_at
			FROM rectification_transitions
			WHERE rectification_id::text = ANY($1)
			ORDER BY created_at ASC`, ids)
		if tErr == nil {
			defer tRows.Close()
			for tRows.Next() {
				var tr domain.RectificationTransition
				var evRaw []byte
				if tRows.Scan(&tr.ID, &tr.RectificationID, &tr.FromStatus, &tr.ToStatus, &tr.Actor, &tr.Notes, &evRaw, &tr.CreatedAt) == nil {
					_ = json.Unmarshal(evRaw, &tr.EvidenceURLs)
					if idx, ok := rectIdx[tr.RectificationID]; ok {
						out[idx].Transitions = append(out[idx].Transitions, tr)
					}
				}
			}
		}
	}
	return out, rows.Err()
}

func (s *PGStore) CreateRectification(ctx context.Context, r *domain.Rectification) error {
	if r.Code == "" {
		r.Code = s.nextSeqCode(ctx, "REC", "seq_rectification_code")
	}
	if err := s.Pool.QueryRow(ctx, `
		INSERT INTO rectifications (code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, escalated_to_hq, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::date,$13,$14,$15) RETURNING id, created_at`,
		r.Code, r.LocationID, r.InspectionID, r.InspectionItemID, r.DeviceID, r.Title, r.Description,
		r.ImpactScope, r.RiskLevel, r.OwnerName, r.VendorID, r.DueDate, r.VerifyCriteria, r.EscalatedToHQ, r.CreatedBy,
	).Scan(&r.ID, &r.CreatedAt); err != nil {
		return err
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,'','open',$2,$3)`, r.ID, r.CreatedBy, r.Description)
	return nil
}

func (s *PGStore) StartRectification(ctx context.Context, id, actor, vendorGuard, notes string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, vid string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &vid); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if vendorGuard != "" && vid != vendorGuard {
		return fmt.Errorf("forbidden: 仅本司整改单可接单")
	}
	if curStatus != "open" && curStatus != "rejected" {
		return fmt.Errorf("当前状态 %q 不允许转为整改中（仅 open/rejected）", curStatus)
	}
	if _, err := tx.Exec(ctx, `UPDATE rectifications SET status = 'in_progress', updated_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,$2,'in_progress',$3,$4)`, id, curStatus, actor, notes)
	return tx.Commit(ctx)
}

func (s *PGStore) SubmitRectification(ctx context.Context, id, actor, vendorGuard, notes string, evidenceURLs []string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, vid string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(vendor_id::text,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &vid); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if vendorGuard != "" && vid != vendorGuard {
		return fmt.Errorf("forbidden: 无权提交非本司整改单")
	}
	if curStatus != "open" && curStatus != "in_progress" && curStatus != "rejected" {
		return fmt.Errorf("当前状态 %q 不允许提交验收（已闭环或已提交）", curStatus)
	}

	evJSON, _ := json.Marshal(evidenceURLs)
	if _, err := tx.Exec(ctx, `
		UPDATE rectifications
		SET status = 'submitted', fix_notes = $2, fix_evidence_urls = COALESCE($3::jsonb, fix_evidence_urls),
		    submitted_by = $4, submitted_at = now(), updated_at = now()
		WHERE id = $1`, id, notes, evJSON, actor); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes, evidence_urls)
		VALUES ($1,$2,'submitted',$3,$4,COALESCE($5::jsonb,'[]'::jsonb))`, id, curStatus, actor, notes, evJSON)
	return tx.Commit(ctx)
}

func (s *PGStore) VerifyRectification(ctx context.Context, id, actor, decision, notes string) error {
	if decision != "verified" && decision != "rejected" {
		return fmt.Errorf("decision must be verified or rejected")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, submittedBy string
	if err := tx.QueryRow(ctx, `SELECT status, COALESCE(submitted_by,'') FROM rectifications WHERE id = $1 FOR UPDATE`, id).Scan(&curStatus, &submittedBy); err != nil {
		return fmt.Errorf("rectification not found")
	}
	if curStatus != "submitted" {
		return fmt.Errorf("仅待复验 (submitted) 状态的整改单可执行复验，当前状态为 %q", curStatus)
	}
	if decision == "verified" && submittedBy != "" && submittedBy == actor {
		return fmt.Errorf("合规要求：提交人与复验核销人不能为同一账号 (%s)", actor)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE rectifications
		SET status = $2, verified_by = $3, verified_at = now(), verify_notes = $4, updated_at = now()
		WHERE id = $1`, id, decision, actor, notes); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO rectification_transitions (rectification_id, from_status, to_status, actor, notes)
		VALUES ($1,'submitted',$2,$3,$4)`, id, decision, actor, notes)
	return tx.Commit(ctx)
}

// --- Incidents & Cross-Workplace Similar-Cause Search ---

func (s *PGStore) ListIncidents(ctx context.Context, category, carrier, deviceModel, vendorID, profileID string, scope *domain.ScopeFilter) ([]domain.Incident, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT inc.id, inc.code, inc.location_id, l.name, inc.device_id, COALESCE(d.name,''), inc.circuit_id,
		       inc.vendor_id, COALESCE(v.name,''), inc.zone_id, inc.profile_id, inc.related_event_id, inc.title, inc.severity, inc.category,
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
		  AND ($5 = '' OR inc.profile_id::text = $5)
		ORDER BY inc.started_at DESC`, category, carrier, deviceModel, vendorID, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Incident, 0)
	for rows.Next() {
		var inc domain.Incident
		if err := rows.Scan(&inc.ID, &inc.Code, &inc.LocationID, &inc.LocationName, &inc.DeviceID, &inc.DeviceName,
			&inc.CircuitID, &inc.VendorID, &inc.VendorName, &inc.ZoneID, &inc.ProfileID, &inc.RelatedEventID, &inc.Title, &inc.Severity, &inc.Category,
			&inc.Carrier, &inc.DeviceModel, &inc.AffectedWorkstations, &inc.StartedAt, &inc.RecoveredAt,
			&inc.DowntimeMinutes, &inc.RootCause, &inc.ActionItems, &inc.HQCoordinationNote, &inc.CreatedBy, &inc.CreatedAt); err != nil {
			return nil, err
		}
		if scope != nil && scope.Restricted {
			if scope.VendorID != "" {
				if inc.VendorID == nil || *inc.VendorID != scope.VendorID {
					continue
				}
			} else if !scope.AllowsLocation(inc.LocationID) {
				continue
			}
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateIncident(ctx context.Context, inc *domain.Incident) error {
	if inc.Code == "" {
		inc.Code = s.nextSeqCode(ctx, "INC", "seq_incident_code")
	}
	if inc.StartedAt.IsZero() {
		inc.StartedAt = time.Now()
	}
	// Derive downtime_minutes automatically from recovered_at - started_at when unset
	if inc.RecoveredAt != nil && !inc.RecoveredAt.IsZero() && inc.DowntimeMinutes <= 0 {
		diff := int(math.Round(inc.RecoveredAt.Sub(inc.StartedAt).Minutes()))
		if diff > 0 {
			inc.DowntimeMinutes = diff
		}
	}
	// Link affected_workstations from workplace_zones if zone_id is provided and count is unset
	if inc.ZoneID != nil && *inc.ZoneID != "" && inc.AffectedWorkstations <= 0 {
		var wsCnt int
		if s.Pool.QueryRow(ctx, `SELECT workstation_count FROM workplace_zones WHERE id = $1`, *inc.ZoneID).Scan(&wsCnt) == nil && wsCnt > 0 {
			inc.AffectedWorkstations = wsCnt
		}
	}
	// Populate profile_id automatically from device if device_id is given
	if inc.DeviceID != nil && *inc.DeviceID != "" && inc.ProfileID == nil {
		var pid string
		if s.Pool.QueryRow(ctx, `SELECT profile_id::text FROM devices WHERE id = $1`, *inc.DeviceID).Scan(&pid) == nil && pid != "" {
			inc.ProfileID = &pid
		}
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO incidents (code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21) RETURNING id, created_at`,
		inc.Code, inc.LocationID, inc.DeviceID, inc.CircuitID, inc.VendorID, inc.ZoneID, inc.ProfileID, inc.RelatedEventID, inc.Title,
		inc.Severity, inc.Category, inc.Carrier, inc.DeviceModel, inc.AffectedWorkstations, inc.StartedAt,
		inc.RecoveredAt, inc.DowntimeMinutes, inc.RootCause, inc.ActionItems, inc.HQCoordinationNote, inc.CreatedBy,
	).Scan(&inc.ID, &inc.CreatedAt)
}

func (s *PGStore) SaveAccessAuditRecord(ctx context.Context, locationID *string, actor string, res domain.AccessAuditResult) {
	raw, _ := json.Marshal(res.Violations)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO access_audit_records (location_id, audited_by, total_badge_holders, total_departed, violation_count, violations_json)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		locationID, actor, res.TotalBadgeHolders, res.TotalDeparted, res.ViolationCount, raw)
}

// --- Attachments (Scoped + Metadata Bound) ---

func (s *PGStore) InsertAttachment(ctx context.Context, a *domain.Attachment) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO attachments (file_name, content_type, size_bytes, storage_path, uploaded_by, location_id, entity_type, entity_id, vendor_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id, created_at`,
		a.FileName, a.ContentType, a.SizeBytes, a.StoragePath, a.UploadedBy, a.LocationID, a.EntityType, a.EntityID, a.VendorID).Scan(&a.ID, &a.CreatedAt)
}

func (s *PGStore) GetAttachment(ctx context.Context, id string) (*domain.Attachment, error) {
	var a domain.Attachment
	err := s.Pool.QueryRow(ctx, `
		SELECT id, file_name, content_type, size_bytes, storage_path, uploaded_by, location_id::text, entity_type, entity_id::text, vendor_id::text, created_at
		FROM attachments WHERE id = $1`, id).Scan(
		&a.ID, &a.FileName, &a.ContentType, &a.SizeBytes, &a.StoragePath, &a.UploadedBy, &a.LocationID, &a.EntityType, &a.EntityID, &a.VendorID, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// --- Monthly Report Generator (Strict [MonthStart, NextMonthStart) Filtering + Immutable Snapshots) ---

func (s *PGStore) BuildMonthlyReport(ctx context.Context, month string, scope *domain.ScopeFilter) (*domain.MonthlyReport, error) {
	monthStart, monthEnd, normMonth := ShanghaiMonthBounds(month)
	ov, err := s.BuildGovernanceOverview(ctx, false, scope)
	if err != nil {
		return nil, err
	}

	allInsps, _ := s.ListInspections(ctx, "", scope)
	completedInMonth := make([]domain.Inspection, 0)
	for _, ins := range allInsps {
		if ins.Status == "completed" && ins.CompletedAt != nil && !ins.CompletedAt.Before(monthStart) && ins.CompletedAt.Before(monthEnd) {
			completedInMonth = append(completedInMonth, ins)
		}
	}

	// Point-in-time overdue evaluation as of end of requested month
	rRows, _ := s.Pool.Query(ctx, `
		SELECT r.id, r.code, r.location_id, l.name, r.title, r.risk_level, r.owner_name,
		       r.vendor_id, COALESCE(v.name,''), to_char(r.due_date,'YYYY-MM-DD'), r.status, r.escalated_to_hq
		FROM rectifications r
		JOIN locations l ON l.id = r.location_id
		LEFT JOIN vendors v ON v.id = r.vendor_id
		WHERE r.created_at < $1
		  AND (r.verified_at IS NULL OR r.verified_at >= $1)
		  AND r.due_date < ($1 AT TIME ZONE 'Asia/Shanghai')::date
		ORDER BY r.due_date ASC`, monthEnd)
	overdueInMonth := make([]domain.Rectification, 0)
	if rRows != nil {
		for rRows.Next() {
			var r domain.Rectification
			if rRows.Scan(&r.ID, &r.Code, &r.LocationID, &r.LocationName, &r.Title, &r.RiskLevel, &r.OwnerName,
				&r.VendorID, &r.VendorName, &r.DueDate, &r.Status, &r.EscalatedToHQ) == nil {
				if !scope.AllowsLocation(r.LocationID) && !(scope != nil && scope.VendorID != "" && r.VendorID != nil && *r.VendorID == scope.VendorID) {
					continue
				}
				r.IsOverdue = true
				overdueInMonth = append(overdueInMonth, r)
			}
		}
		rRows.Close()
	}

	allIncs, _ := s.ListIncidents(ctx, "", "", "", "", "", scope)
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
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM monthly_report_snapshots
		WHERE month = $1 AND scope_key = $2`, rep.Month, scopeKey).Scan(&nextVer)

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
	if err := s.Pool.QueryRow(ctx, `
		INSERT INTO inspection_plans (code, month, target_coverage_pct, random_seed, risk_weights, candidate_pool, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		plan.Code, plan.Month, plan.TargetCoveragePct, plan.RandomSeed, wJSON, poolJSON, plan.CreatedBy).Scan(&plan.ID, &plan.CreatedAt); err != nil {
		return nil, err
	}
	for i := range plan.Items {
		plan.Items[i].PlanID = plan.ID
		_ = s.Pool.QueryRow(ctx, `
			INSERT INTO inspection_plan_items (plan_id, location_id, site_name, selection_reason, risk_score)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			plan.ID, plan.Items[i].LocationID, plan.Items[i].SiteName, plan.Items[i].SelectionReason, plan.Items[i].RiskScore).Scan(&plan.Items[i].ID)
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
		iRows, _ := s.Pool.Query(ctx, `
			SELECT id, plan_id, location_id::text, site_name, selection_reason, risk_score, inspection_id::text
			FROM inspection_plan_items WHERE plan_id = $1 ORDER BY risk_score DESC`, p.ID)
		if iRows != nil {
			for iRows.Next() {
				var it domain.InspectionPlanItem
				if iRows.Scan(&it.ID, &it.PlanID, &it.LocationID, &it.SiteName, &it.SelectionReason, &it.RiskScore, &it.InspectionID) == nil {
					if scope.AllowsLocation(it.LocationID) {
						p.Items = append(p.Items, it)
					}
				}
			}
			iRows.Close()
		}
		out = append(out, p)
	}
	return out, rows.Err()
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
	todayStr := time.Now().In(ShanghaiLoc).Format("2006-01-02")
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
		  AND r.due_date < $1::date
		RETURNING r.id::text, r.code, r.location_id::text, l.name, r.title, r.risk_level, r.owner_name, to_char(r.due_date, 'YYYY-MM-DD'), r.status`, todayStr)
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

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

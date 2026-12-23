package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"dcim/internal/domain"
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

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

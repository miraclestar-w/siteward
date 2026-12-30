package store

import (
	"context"
	"encoding/json"
	"time"

	"dcim/internal/domain"
)

// Compatibility policy entry points for existing store callers.
func DefaultRiskWeights() domain.RiskWeightsConfig { return domain.DefaultRiskWeights() }
func CalculateWorkplaceRiskScore(overdueRects, openHighRects, incidents90d, daysSinceInspect int, hasDualCircuits bool) (int, string, string) {
	return domain.CalculateWorkplaceRiskScore(overdueRects, openHighRects, incidents90d, daysSinceInspect, hasDualCircuits)
}
func CalculateWorkplaceRiskScoreWithWeights(overdueRects, openHighRects, incidents90d, daysSinceInspect int, hasDualCircuits, isRenovated bool, w domain.RiskWeightsConfig) (int, string, string) {
	return domain.CalculateWorkplaceRiskScoreWithWeights(overdueRects, openHighRects, incidents90d, daysSinceInspect, hasDualCircuits, isRenovated, w)
}

func RunAccessAudit(badgeLines, departedLines []string) domain.AccessAuditResult {
	return domain.RunAccessAudit(badgeLines, departedLines)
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

// ExpandLocationScopes expands site/building/floor IDs downward to include all descendants without granting ancestors.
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
	return out, rows.Err()
}

// VendorGovernanceLocations returns all descendant location IDs where the vendor has rectifications or circuits.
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
	if err := domain.ValidateRiskWeights(w); err != nil {
		return err
	}
	raw, _ := json.Marshal(w)
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO governance_settings (id, risk_weights, updated_by, updated_at)
		VALUES ('default', $1, $2, now())
		ON CONFLICT (id) DO UPDATE SET risk_weights = EXCLUDED.risk_weights, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		raw, actor)
	return err
}

func (s *PGStore) LoadGovernanceOverview(ctx context.Context, scope *domain.ScopeFilter) (*domain.GovernanceOverviewData, error) {
	weights := s.GetGovernanceRiskWeights(ctx)
	restricted := scope != nil && scope.Restricted
	allowed := scope.LocationIDs()
	vendor := ""
	if scope != nil {
		vendor = scope.VendorID
	}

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
			WHERE r.type = 'room' AND (NOT $1::boolean OR EXISTS (SELECT 1 FROM anc permitted WHERE permitted.leaf_id=r.id AND permitted.id::text=ANY($2::text[])))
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
				SELECT gov_id, gov_id AS loc_id FROM site_agg WHERE (NOT $1::boolean OR gov_id::text=ANY($2::text[]))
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
 WHERE ($3::text='' OR rt.vendor_id::text=$3)
			GROUP BY m.gov_id
		),
		inc_agg AS (
			SELECT m.gov_id, count(*) AS cnt
			FROM incidents inc JOIN gov_loc_map m ON m.loc_id = inc.location_id
			WHERE inc.started_at > now() - interval '90 days' AND ($3::text='' OR inc.vendor_id::text=$3)
			GROUP BY m.gov_id
		),
		insp_agg AS (
			SELECT m.gov_id, max(ins.completed_at) AS last_at
			FROM inspections ins JOIN gov_loc_map m ON m.loc_id = ins.location_id
			WHERE ins.status = 'completed' AND $3::text=''
                  AND EXISTS (SELECT 1 FROM inspection_items ii WHERE ii.inspection_id = ins.id AND ii.result IN ('pass', 'fail'))
			GROUP BY m.gov_id
		),
		cir_agg AS (
			SELECT m.gov_id, count(*) >= 2 AS has_dual
			FROM circuits cir JOIN gov_loc_map m ON m.loc_id = cir.location_id
			WHERE cir.status = 'active' AND ($3::text='' OR cir.vendor_id::text=$3)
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
		ORDER BY sa.gov_code`, restricted, allowed, vendor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	data := &domain.GovernanceOverviewData{Weights: weights, Workplaces: make([]domain.WorkplaceRiskFacts, 0)}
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

		if lastInsp != nil {
			*lastInsp = lastInsp.In(ShanghaiLoc)
		}
		data.Workplaces = append(data.Workplaces, domain.WorkplaceRiskFacts{Summary: ws, OpenHigh: openHigh, LastInspection: lastInsp, ChildRoomIDs: childRoomIDs})
	}
	// Pending verification remains a best-effort supplementary query, matching the existing contract.
	pvRows, err := s.Pool.Query(ctx, `SELECT location_id::text, COALESCE(vendor_id::text,'') FROM rectifications WHERE status = 'submitted'`)
	if err == nil {
		for pvRows.Next() {
			var pending domain.PendingVerification
			if pvRows.Scan(&pending.LocationID, &pending.VendorID) == nil {
				data.Pending = append(data.Pending, pending)
			}
		}
		pvRows.Close()
	}
	return data, rows.Err()
}

// BuildGovernanceOverview keeps reports, plans and Wiki on the same domain projection.
func (s *PGStore) BuildGovernanceOverview(ctx context.Context, telemetryEnabled bool, scope *domain.ScopeFilter) (*domain.GovernanceOverview, error) {
	data, err := s.LoadGovernanceOverview(ctx, scope)
	if err != nil {
		return nil, err
	}
	return domain.BuildGovernanceOverview(data, telemetryEnabled, scope, time.Now()), nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

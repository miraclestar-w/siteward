package store

import (
	"context"
	"fmt"
	"strings"

	"dcim/internal/domain"
)

// SearchHit represents one matched entity returned by the global command palette search.
type SearchHit struct {
	Kind       string `json:"kind"` // room | device | rectification | circuit | incident | wiki
	ID         string `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Badge      string `json:"badge"`
	LocationID string `json:"location_id,omitempty"`
	Status     string `json:"status,omitempty"`
}

// GlobalSearchResult groups cross-module search hits with strict RBAC scoping.
type GlobalSearchResult struct {
	Query          string      `json:"query"`
	Rooms          []SearchHit `json:"rooms"`
	Devices        []SearchHit `json:"devices"`
	Rectifications []SearchHit `json:"rectifications"`
	Circuits       []SearchHit `json:"circuits"`
	Incidents      []SearchHit `json:"incidents"`
	WikiPages      []SearchHit `json:"wiki_pages"`
	Total          int         `json:"total"`
}

func escapeILIKEPattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(q)) + "%"
}

func scopeLocationIDs(scope *domain.ScopeFilter) []string {
	if scope == nil || !scope.Restricted || len(scope.Locations) == 0 {
		return nil
	}
	ids := make([]string, 0, len(scope.Locations))
	for id := range scope.Locations {
		if strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// GlobalSearch queries rooms, devices, rectifications, circuits, incidents, and wiki pages
// while enforcing room-level and vendor-level RBAC restrictions directly in SQL.
func (s *PGStore) GlobalSearch(ctx context.Context, rawQuery string, limit int, scope *domain.ScopeFilter) (*GlobalSearchResult, error) {
	q := strings.TrimSpace(rawQuery)
	if limit <= 0 {
		limit = 6
	}
	if limit > 20 {
		limit = 20
	}
	res := &GlobalSearchResult{
		Query:          q,
		Rooms:          make([]SearchHit, 0),
		Devices:        make([]SearchHit, 0),
		Rectifications: make([]SearchHit, 0),
		Circuits:       make([]SearchHit, 0),
		Incidents:      make([]SearchHit, 0),
		WikiPages:      make([]SearchHit, 0),
	}
	if q == "" {
		return res, nil
	}

	pattern := escapeILIKEPattern(q)
	isVendor := scope != nil && scope.Restricted && scope.VendorID != ""
	isRoomRestricted := scope != nil && scope.Restricted && !isVendor
	allowedLocs := scopeLocationIDs(scope)
	if isRoomRestricted && len(allowedLocs) == 0 {
		// Restricted non-vendor user with zero assigned rooms: only wiki pages remain visible.
		if wikiHits, err := s.searchWikiPages(ctx, pattern, limit); err == nil {
			res.WikiPages = wikiHits
			res.Total = len(wikiHits)
		}
		return res, nil
	}

	if !isVendor {
		// 1. Rooms
		roomRows, err := s.Pool.Query(ctx, `
			SELECT l.id::text, l.name, l.code,
			       (SELECT count(*) FROM racks rk WHERE rk.room_id = l.id) AS rack_cnt
			FROM locations l
			WHERE l.type = 'room'
			  AND (l.name ILIKE $1 ESCAPE '\' OR l.code ILIKE $1 ESCAPE '\')
			  AND (NOT $2::bool OR l.id::text = ANY($3::text[]))
			ORDER BY l.name ASC
			LIMIT $4`, pattern, isRoomRestricted, allowedLocs, limit)
		if err != nil {
			return nil, fmt.Errorf("search rooms: %w", err)
		}
		for roomRows.Next() {
			var id, name, code string
			var rackCnt int
			if err := roomRows.Scan(&id, &name, &code, &rackCnt); err == nil {
				res.Rooms = append(res.Rooms, SearchHit{
					Kind:       "room",
					ID:         id,
					Title:      name,
					Subtitle:   code,
					Badge:      fmt.Sprintf("%d 柜", rackCnt),
					LocationID: id,
				})
			}
		}
		roomRows.Close()

		// 2. Devices
		devRows, err := s.Pool.Query(ctx, `
			SELECT d.id::text, d.room_id::text, d.name, COALESCE(d.mgmt_ip,''), COALESCE(d.asset_tag,''),
			       COALESCE(d.serial_number,''), d.status, COALESCE(dp.vendor,''), COALESCE(dp.model,'')
			FROM devices d
			LEFT JOIN device_profiles dp ON dp.id = d.profile_id
			WHERE (d.name ILIKE $1 ESCAPE '\'
			    OR d.mgmt_ip ILIKE $1 ESCAPE '\'
			    OR d.asset_tag ILIKE $1 ESCAPE '\'
			    OR d.serial_number ILIKE $1 ESCAPE '\'
			    OR COALESCE(dp.model,'') ILIKE $1 ESCAPE '\'
			    OR COALESCE(dp.vendor,'') ILIKE $1 ESCAPE '\')
			  AND (NOT $2::bool OR d.room_id::text = ANY($3::text[]))
			ORDER BY d.name ASC
			LIMIT $4`, pattern, isRoomRestricted, allowedLocs, limit)
		if err != nil {
			return nil, fmt.Errorf("search devices: %w", err)
		}
		for devRows.Next() {
			var id, roomID, name, ip, tag, sn, status, vendor, model string
			if err := devRows.Scan(&id, &roomID, &name, &ip, &tag, &sn, &status, &vendor, &model); err == nil {
				badge := ip
				if badge == "" {
					badge = tag
				}
				if badge == "" {
					badge = sn
				}
				res.Devices = append(res.Devices, SearchHit{
					Kind:       "device",
					ID:         id,
					Title:      name,
					Subtitle:   strings.TrimSpace(vendor + " " + model),
					Badge:      badge,
					LocationID: roomID,
					Status:     status,
				})
			}
		}
		devRows.Close()

		// 3. Circuits
		circRows, err := s.Pool.Query(ctx, `
			SELECT c.id::text, c.location_id::text, c.circuit_code, c.carrier, c.role, c.bandwidth_mbps, c.status, COALESCE(l.name,'')
			FROM circuits c
			LEFT JOIN locations l ON l.id = c.location_id
			WHERE (c.circuit_code ILIKE $1 ESCAPE '\'
			    OR c.carrier ILIKE $1 ESCAPE '\'
			    OR COALESCE(c.gateway_interface,'') ILIKE $1 ESCAPE '\'
			    OR COALESCE(l.name,'') ILIKE $1 ESCAPE '\')
			  AND (NOT $2::bool OR c.location_id::text = ANY($3::text[]))
			ORDER BY c.created_at DESC
			LIMIT $4`, pattern, isRoomRestricted, allowedLocs, limit)
		if err != nil {
			return nil, fmt.Errorf("search circuits: %w", err)
		}
		for circRows.Next() {
			var id, locID, code, carrier, role, status, locName string
			var bw int
			if err := circRows.Scan(&id, &locID, &code, &carrier, &role, &bw, &status, &locName); err == nil {
				res.Circuits = append(res.Circuits, SearchHit{
					Kind:       "circuit",
					ID:         id,
					Title:      fmt.Sprintf("%s · %s", carrier, code),
					Subtitle:   fmt.Sprintf("%s · %s · %d Mbps", locName, role, bw),
					Badge:      status,
					LocationID: locID,
					Status:     status,
				})
			}
		}
		circRows.Close()
	}

	// 4. Rectifications (scoped by vendor_id or location_id)
	vendorID := ""
	if isVendor {
		vendorID = scope.VendorID
	}
	rectRows, err := s.Pool.Query(ctx, `
		SELECT r.id::text, r.location_id::text, r.code, r.title, r.status, r.risk_level, COALESCE(l.name,'')
		FROM rectifications r
		LEFT JOIN locations l ON l.id = r.location_id
		WHERE (r.code ILIKE $1 ESCAPE '\'
		    OR r.title ILIKE $1 ESCAPE '\'
		    OR r.description ILIKE $1 ESCAPE '\'
		    OR r.owner_name ILIKE $1 ESCAPE '\')
		  AND ($2 = '' OR r.vendor_id::text = $2)
		  AND (NOT $3::bool OR r.location_id::text = ANY($4::text[]))
		ORDER BY r.updated_at DESC
		LIMIT $5`, pattern, vendorID, isRoomRestricted, allowedLocs, limit)
	if err != nil {
		return nil, fmt.Errorf("search rectifications: %w", err)
	}
	for rectRows.Next() {
		var id, locID, code, title, status, risk, locName string
		if err := rectRows.Scan(&id, &locID, &code, &title, &status, &risk, &locName); err == nil {
			res.Rectifications = append(res.Rectifications, SearchHit{
				Kind:       "rectification",
				ID:         id,
				Title:      fmt.Sprintf("%s %s", code, title),
				Subtitle:   fmt.Sprintf("%s · 风险 %s", locName, strings.ToUpper(risk)),
				Badge:      status,
				LocationID: locID,
				Status:     status,
			})
		}
	}
	rectRows.Close()

	// 5. Incidents (scoped by vendor_id or location_id)
	incRows, err := s.Pool.Query(ctx, `
		SELECT inc.id::text, inc.location_id::text, inc.code, inc.title, inc.severity, inc.category, COALESCE(l.name,'')
		FROM incidents inc
		LEFT JOIN locations l ON l.id = inc.location_id
		WHERE (inc.code ILIKE $1 ESCAPE '\'
		    OR inc.title ILIKE $1 ESCAPE '\'
		    OR inc.root_cause ILIKE $1 ESCAPE '\'
		    OR inc.carrier ILIKE $1 ESCAPE '\'
		    OR inc.device_model ILIKE $1 ESCAPE '\')
		  AND ($2 = '' OR inc.vendor_id::text = $2)
		  AND (NOT $3::bool OR inc.location_id::text = ANY($4::text[]))
		ORDER BY inc.started_at DESC
		LIMIT $5`, pattern, vendorID, isRoomRestricted, allowedLocs, limit)
	if err != nil {
		return nil, fmt.Errorf("search incidents: %w", err)
	}
	for incRows.Next() {
		var id, locID, code, title, sev, cat, locName string
		if err := incRows.Scan(&id, &locID, &code, &title, &sev, &cat, &locName); err == nil {
			res.Incidents = append(res.Incidents, SearchHit{
				Kind:       "incident",
				ID:         id,
				Title:      fmt.Sprintf("%s %s", code, title),
				Subtitle:   fmt.Sprintf("%s · %s", locName, cat),
				Badge:      strings.ToUpper(sev),
				LocationID: locID,
				Status:     sev,
			})
		}
	}
	incRows.Close()

	// 6. Wiki pages (internal users only)
	if !isVendor {
		wikiHits, err := s.searchWikiPages(ctx, pattern, limit)
		if err != nil {
			return nil, fmt.Errorf("search wiki: %w", err)
		}
		res.WikiPages = wikiHits
	}

	res.Total = len(res.Rooms) + len(res.Devices) + len(res.Rectifications) +
		len(res.Circuits) + len(res.Incidents) + len(res.WikiPages)
	return res, nil
}

func (s *PGStore) searchWikiPages(ctx context.Context, pattern string, limit int) ([]SearchHit, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT doc_key, section, title
		FROM wiki_sync_pages
		WHERE title ILIKE $1 ESCAPE '\'
		   OR doc_key ILIKE $1 ESCAPE '\'
		   OR markdown ILIKE $1 ESCAPE '\'
		ORDER BY last_synced_at DESC
		LIMIT $2`, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SearchHit, 0)
	for rows.Next() {
		var key, section, title string
		if err := rows.Scan(&key, &section, &title); err == nil {
			out = append(out, SearchHit{
				Kind:     "wiki",
				ID:       key,
				Title:    title,
				Subtitle: key,
				Badge:    section,
			})
		}
	}
	return out, rows.Err()
}

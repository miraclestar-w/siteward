package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// LinkTraceHop represents one physical node/port along an end-to-end cable/fiber trace.
type LinkTraceHop struct {
	Hop            int    `json:"hop"`
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name"`
	DeviceCategory string `json:"device_category"`
	RoomID         string `json:"room_id"`
	RackCode       string `json:"rack_code,omitempty"`
	InterfaceID    string `json:"interface_id"`
	InterfaceName  string `json:"interface_name"`
	PortCategory   string `json:"port_category"`
	SpeedMbps      int    `json:"speed_mbps"`
	OperStatus     string `json:"oper_status"`
	PeerLabel      string `json:"peer_label,omitempty"`
	CableType      string `json:"cable_type,omitempty"`
	CableColor     string `json:"cable_color,omitempty"`
	IsPassive      bool   `json:"is_passive"`
	StepKind       string `json:"step_kind"` // origin | cable | passive_pass_through | terminal
}

// LinkTraceResult is returned by GET /api/v1/interfaces/{id}/trace.
type LinkTraceResult struct {
	OriginInterfaceID string         `json:"origin_interface_id"`
	Complete          bool           `json:"complete"`
	LoopDetected      bool           `json:"loop_detected"`
	PassiveHops       int            `json:"passive_hops"`
	TotalHops         int            `json:"total_hops"`
	Summary           string         `json:"summary"`
	Hops              []LinkTraceHop `json:"hops"`
}

type tracePortRow struct {
	InterfaceID     string
	DeviceID        string
	DeviceName      string
	DeviceCategory  string
	RoomID          string
	RackCode        string
	InterfaceName   string
	IfIndex         int
	PortCategory    string
	SpeedMbps       int
	OperStatus      string
	PeerInterfaceID string
	PeerLabel       string
	CableType       string
	CableColor      string
	Attrs           map[string]any
}

func isPassiveLinkCategory(cat string) bool {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case "odf", "patch_panel", "fiber_tray", "media_converter", "cable_manager":
		return true
	default:
		return false
	}
}

// pairPassivePortName derives conventional front/rear or A/B paired port names inside a passive ODF/patch panel.
func pairPassivePortName(name string) []string {
	n := strings.TrimSpace(name)
	if n == "" {
		return nil
	}
	pairs := [][2]string{
		{"-F", "-R"}, {"-f", "-r"},
		{"_F", "_R"}, {"_f", "_r"},
		{"-Front", "-Rear"}, {"-front", "-rear"},
		{"Front-", "Rear-"}, {"front-", "rear-"},
		{"IN-", "OUT-"}, {"in-", "out-"},
		{"-IN", "-OUT"}, {"-in", "-out"},
		{"A", "B"},
	}
	var out []string
	for _, p := range pairs {
		if strings.HasSuffix(n, p[0]) {
			out = append(out, strings.TrimSuffix(n, p[0])+p[1])
		} else if strings.HasSuffix(n, p[1]) {
			out = append(out, strings.TrimSuffix(n, p[1])+p[0])
		} else if strings.HasPrefix(n, p[0]) {
			out = append(out, p[1]+strings.TrimPrefix(n, p[0]))
		} else if strings.HasPrefix(n, p[1]) {
			out = append(out, p[0]+strings.TrimPrefix(n, p[1]))
		}
	}
	return out
}

func (s *PGStore) loadTracePort(ctx context.Context, ifID string) (*tracePortRow, error) {
	var row tracePortRow
	var rawAttrs []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT i.id::text, i.device_id::text, d.name, COALESCE(dp.category, ''),
		       d.room_id::text, COALESCE(r.code, ''), i.name, COALESCE(i.if_index, 0),
		       i.port_category, i.speed_mbps, i.oper_status,
		       COALESCE(i.peer_interface_id::text, ''), COALESCE(i.peer_label, ''),
		       COALESCE(i.cable_type, ''), COALESCE(i.cable_color, ''),
		       COALESCE(i.attrs, '{}'::jsonb)
		FROM interfaces i
		JOIN devices d ON d.id = i.device_id
		LEFT JOIN device_profiles dp ON dp.id = d.profile_id
		LEFT JOIN racks r ON r.id = d.rack_id
		WHERE i.id = $1::uuid
	`, ifID).Scan(
		&row.InterfaceID, &row.DeviceID, &row.DeviceName, &row.DeviceCategory,
		&row.RoomID, &row.RackCode, &row.InterfaceName, &row.IfIndex,
		&row.PortCategory, &row.SpeedMbps, &row.OperStatus,
		&row.PeerInterfaceID, &row.PeerLabel, &row.CableType, &row.CableColor,
		&rawAttrs,
	)
	if err != nil {
		return nil, err
	}
	row.Attrs = map[string]any{}
	if len(rawAttrs) > 0 {
		_ = json.Unmarshal(rawAttrs, &row.Attrs)
	}
	return &row, nil
}

func (s *PGStore) findReversePeerPort(ctx context.Context, targetIfID string, visited map[string]bool) (string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text FROM interfaces WHERE peer_interface_id = $1::uuid LIMIT 4
	`, targetIfID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var cand string
		if err := rows.Scan(&cand); err == nil && cand != "" && !visited[cand] {
			return cand, nil
		}
	}
	return "", nil
}

func (s *PGStore) findPassivePairedPort(ctx context.Context, cur *tracePortRow, visited map[string]bool) (string, error) {
	// 1. Explicit paired/rear interface id in attrs
	for _, key := range []string{"paired_interface_id", "rear_interface_id", "front_interface_id", "pass_through_interface_id"} {
		if v, ok := cur.Attrs[key].(string); ok && strings.TrimSpace(v) != "" && !visited[v] {
			return strings.TrimSpace(v), nil
		}
	}

	// 2. Conventional paired port name on the same passive device
	candidates := pairPassivePortName(cur.InterfaceName)
	if len(candidates) > 0 {
		var id string
		err := s.Pool.QueryRow(ctx, `
			SELECT id::text FROM interfaces
			WHERE device_id = $1::uuid AND id <> $2::uuid AND name = ANY($3)
			LIMIT 1
		`, cur.DeviceID, cur.InterfaceID, candidates).Scan(&id)
		if err == nil && id != "" && !visited[id] {
			return id, nil
		}
	}

	// 3. Same if_index (front/rear pair) or shared patch_group/circuit_id
	if cur.IfIndex > 0 {
		var id string
		err := s.Pool.QueryRow(ctx, `
			SELECT id::text FROM interfaces
			WHERE device_id = $1::uuid AND id <> $2::uuid AND if_index = $3
			LIMIT 1
		`, cur.DeviceID, cur.InterfaceID, cur.IfIndex).Scan(&id)
		if err == nil && id != "" && !visited[id] {
			return id, nil
		}
	}

	for _, key := range []string{"patch_group", "circuit_id"} {
		if val, ok := cur.Attrs[key].(string); ok && strings.TrimSpace(val) != "" {
			var id string
			err := s.Pool.QueryRow(ctx, `
				SELECT id::text FROM interfaces
				WHERE device_id = $1::uuid AND id <> $2::uuid AND attrs->>$3 = $4
				LIMIT 1
			`, cur.DeviceID, cur.InterfaceID, key, strings.TrimSpace(val)).Scan(&id)
			if err == nil && id != "" && !visited[id] {
				return id, nil
			}
		}
	}

	return "", nil
}

// TraceInterfacePath traces multi-hop physical connectivity starting from originIfID,
// automatically passing through passive ODF / patch-panel devices until reaching an active endpoint.
func (s *PGStore) TraceInterfacePath(ctx context.Context, originIfID string, maxHops int) (*LinkTraceResult, error) {
	if maxHops <= 0 || maxHops > 24 {
		maxHops = 12
	}
	origin, err := s.loadTracePort(ctx, originIfID)
	if err != nil {
		return nil, err
	}

	res := &LinkTraceResult{
		OriginInterfaceID: origin.InterfaceID,
		Hops:              []LinkTraceHop{},
	}

	visited := map[string]bool{origin.InterfaceID: true}
	cur := origin
	appendHop := func(p *tracePortRow, stepKind string) {
		passive := isPassiveLinkCategory(p.DeviceCategory)
		if passive {
			res.PassiveHops++
		}
		res.Hops = append(res.Hops, LinkTraceHop{
			Hop:            len(res.Hops) + 1,
			DeviceID:       p.DeviceID,
			DeviceName:     p.DeviceName,
			DeviceCategory: p.DeviceCategory,
			RoomID:         p.RoomID,
			RackCode:       p.RackCode,
			InterfaceID:    p.InterfaceID,
			InterfaceName:  p.InterfaceName,
			PortCategory:   p.PortCategory,
			SpeedMbps:      p.SpeedMbps,
			OperStatus:     p.OperStatus,
			PeerLabel:      p.PeerLabel,
			CableType:      p.CableType,
			CableColor:     p.CableColor,
			IsPassive:      passive,
			StepKind:       stepKind,
		})
	}

	appendHop(cur, "origin")

	for len(res.Hops) < maxHops {
		nextID := strings.TrimSpace(cur.PeerInterfaceID)
		if nextID == "" {
			revID, _ := s.findReversePeerPort(ctx, cur.InterfaceID, visited)
			nextID = revID
		}
		if nextID == "" {
			break
		}
		if visited[nextID] {
			res.LoopDetected = true
			break
		}
		nextPort, err := s.loadTracePort(ctx, nextID)
		if err != nil {
			break
		}
		visited[nextPort.InterfaceID] = true

		if !isPassiveLinkCategory(nextPort.DeviceCategory) {
			appendHop(nextPort, "terminal")
			res.Complete = true
			break
		}

		// Arrived at a passive ODF / patch panel: record ingress port and attempt internal pass-through.
		appendHop(nextPort, "cable")

		pairedID, _ := s.findPassivePairedPort(ctx, nextPort, visited)
		if pairedID == "" {
			// Passive node has no paired rear/front port configured; stop cleanly here.
			break
		}
		if visited[pairedID] {
			res.LoopDetected = true
			break
		}
		pairedPort, err := s.loadTracePort(ctx, pairedID)
		if err != nil {
			break
		}
		visited[pairedPort.InterfaceID] = true
		appendHop(pairedPort, "passive_pass_through")
		cur = pairedPort
	}

	res.TotalHops = len(res.Hops)
	if len(res.Hops) <= 1 {
		if origin.PeerLabel != "" {
			res.Summary = fmt.Sprintf("仅登记对端备注「%s」，尚未绑定对端接口 ID", origin.PeerLabel)
		} else {
			res.Summary = "未配置物理对端跳线关系"
		}
	} else {
		first := res.Hops[0]
		last := res.Hops[len(res.Hops)-1]
		if res.PassiveHops > 0 {
			res.Summary = fmt.Sprintf("%s:%s → 经 %d 个无源跳接点 → %s:%s", first.DeviceName, first.InterfaceName, res.PassiveHops, last.DeviceName, last.InterfaceName)
		} else {
			res.Summary = fmt.Sprintf("%s:%s ⇄ %s:%s（直连）", first.DeviceName, first.InterfaceName, last.DeviceName, last.InterfaceName)
		}
	}
	return res, nil
}

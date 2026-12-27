package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// DeviceTimelineEvent unifies lifecycle audit, check-in, rectification, incident, config snapshot and alert records for one device.
type DeviceTimelineEvent struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`     // audit | checkin | rectification | incident | config | event
	Severity   string         `json:"severity"` // info | warning | critical | success
	Title      string         `json:"title"`
	Detail     string         `json:"detail,omitempty"`
	Actor      string         `json:"actor,omitempty"`
	RefCode    string         `json:"ref_code,omitempty"`
	Status     string         `json:"status,omitempty"`
	OccurredAt time.Time      `json:"occurred_at"`
	Meta       map[string]any `json:"meta,omitempty"`
}

// RackCheckInRecord captures a field QR scan / physical verification check-in on a rack.
type RackCheckInRecord struct {
	ID         string    `json:"id"`
	RackID     string    `json:"rack_id"`
	Actor      string    `json:"actor"`
	Condition  string    `json:"condition"` // ok | warning | mismatch | missing
	Note       string    `json:"note,omitempty"`
	Source     string    `json:"source,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}

func checkInConditionMeta(cond string) (label, severity string) {
	switch cond {
	case "ok":
		return "正常在位", "success"
	case "warning":
		return "现场状态异常", "warning"
	case "mismatch":
		return "U位/铭牌不符", "warning"
	case "missing":
		return "缺失或失联", "critical"
	default:
		return "已盘点", "info"
	}
}

func (s *PGStore) GetDeviceTimeline(ctx context.Context, deviceID string, limit int) ([]DeviceTimelineEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	perSource := limit

	var timeline []DeviceTimelineEvent

	// 1. Audit logs targeting this device
	if rows, err := s.Pool.Query(ctx, `
		SELECT id, occurred_at, actor, action, diff
		FROM audit_logs
		WHERE entity_type = 'device' AND entity_id = $1
		ORDER BY occurred_at DESC
		LIMIT $2`, deviceID, perSource); err == nil {
		for rows.Next() {
			var id int64
			var occurredAt time.Time
			var actor, action string
			var diffRaw []byte
			if err := rows.Scan(&id, &occurredAt, &actor, &action, &diffRaw); err != nil {
				continue
			}
			var diff map[string]any
			_ = json.Unmarshal(diffRaw, &diff)
			if action == "field_check_in" {
				cond, _ := diff["condition"].(string)
				note, _ := diff["note"].(string)
				label, sev := checkInConditionMeta(cond)
				timeline = append(timeline, DeviceTimelineEvent{
					ID:         fmt.Sprintf("checkin-%d", id),
					Kind:       "checkin",
					Severity:   sev,
					Title:      "现场盘点打卡 · " + label,
					Detail:     note,
					Actor:      actor,
					Status:     cond,
					OccurredAt: occurredAt,
					Meta:       diff,
				})
				continue
			}
			timeline = append(timeline, DeviceTimelineEvent{
				ID:         fmt.Sprintf("audit-%d", id),
				Kind:       "audit",
				Severity:   "info",
				Title:      "资产变更：" + action,
				Actor:      actor,
				OccurredAt: occurredAt,
				Meta:       diff,
			})
		}
		rows.Close()
	}

	// 2. Associated rectifications
	if rows, err := s.Pool.Query(ctx, `
		SELECT id, code, title, risk_level, status, owner_name, COALESCE(verify_notes, ''), COALESCE(fix_notes, ''), created_at
		FROM rectifications
		WHERE device_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2`, deviceID, perSource); err == nil {
		for rows.Next() {
			var id, code, title, risk, status, owner, verifyNotes, fixNotes string
			var createdAt time.Time
			if err := rows.Scan(&id, &code, &title, &risk, &status, &owner, &verifyNotes, &fixNotes, &createdAt); err != nil {
				continue
			}
			sev := "warning"
			if status == "verified" {
				sev = "success"
			} else if risk == "critical" || risk == "high" {
				sev = "critical"
			}
			detail := fixNotes
			if verifyNotes != "" {
				detail = verifyNotes
			}
			timeline = append(timeline, DeviceTimelineEvent{
				ID:         "rect-" + id,
				Kind:       "rectification",
				Severity:   sev,
				Title:      title,
				Detail:     detail,
				Actor:      owner,
				RefCode:    code,
				Status:     status,
				OccurredAt: createdAt,
				Meta:       map[string]any{"risk_level": risk},
			})
		}
		rows.Close()
	}

	// 3. Associated incidents
	if rows, err := s.Pool.Query(ctx, `
		SELECT id, code, title, severity, category, downtime_minutes, root_cause, started_at, recovered_at, created_by
		FROM incidents
		WHERE device_id = $1::uuid
		ORDER BY started_at DESC
		LIMIT $2`, deviceID, perSource); err == nil {
		for rows.Next() {
			var id, code, title, incSev, category, rootCause, createdBy string
			var downtime int
			var startedAt time.Time
			var recoveredAt *time.Time
			if err := rows.Scan(&id, &code, &title, &incSev, &category, &downtime, &rootCause, &startedAt, &recoveredAt, &createdBy); err != nil {
				continue
			}
			sev := "warning"
			if incSev == "p1" || incSev == "p2" {
				sev = "critical"
			}
			status := "ongoing"
			if recoveredAt != nil {
				status = "recovered"
			}
			timeline = append(timeline, DeviceTimelineEvent{
				ID:         "inc-" + id,
				Kind:       "incident",
				Severity:   sev,
				Title:      title,
				Detail:     rootCause,
				Actor:      createdBy,
				RefCode:    code,
				Status:     status,
				OccurredAt: startedAt,
				Meta:       map[string]any{"severity": incSev, "category": category, "downtime_minutes": downtime},
			})
		}
		rows.Close()
	}

	// 4. Config snapshots
	if rows, err := s.Pool.Query(ctx, `
		SELECT id, version_ref, source, diff_summary, captured_at
		FROM config_snapshots
		WHERE device_id = $1::uuid
		ORDER BY captured_at DESC
		LIMIT $2`, deviceID, perSource); err == nil {
		for rows.Next() {
			var id, verRef, source, diffSummary string
			var capturedAt time.Time
			if err := rows.Scan(&id, &verRef, &source, &diffSummary, &capturedAt); err != nil {
				continue
			}
			timeline = append(timeline, DeviceTimelineEvent{
				ID:         "cfg-" + id,
				Kind:       "config",
				Severity:   "info",
				Title:      fmt.Sprintf("配置快照归档 (%s)", verRef),
				Detail:     diffSummary,
				Actor:      source,
				RefCode:    verRef,
				Status:     "captured",
				OccurredAt: capturedAt,
			})
		}
		rows.Close()
	}

	// 5. Recent alerts/events on this device
	if rows, err := s.Pool.Query(ctx, `
		SELECT id, event_type, severity, summary, source, occurred_at, resolved_at, COALESCE(acked_by, '')
		FROM events
		WHERE device_id = $1::uuid
		ORDER BY occurred_at DESC
		LIMIT $2`, deviceID, perSource); err == nil {
		for rows.Next() {
			var id int64
			var evType, evSev, summary, source, ackedBy string
			var occurredAt time.Time
			var resolvedAt *time.Time
			if err := rows.Scan(&id, &evType, &evSev, &summary, &source, &occurredAt, &resolvedAt, &ackedBy); err != nil {
				continue
			}
			status := "active"
			sev := evSev
			if resolvedAt != nil {
				status = "resolved"
				sev = "success"
			}
			timeline = append(timeline, DeviceTimelineEvent{
				ID:         fmt.Sprintf("ev-%d", id),
				Kind:       "event",
				Severity:   sev,
				Title:      summary,
				Detail:     evType,
				Actor:      ackedBy,
				Status:     status,
				OccurredAt: occurredAt,
				Meta:       map[string]any{"source": source},
			})
		}
		rows.Close()
	}

	sort.Slice(timeline, func(i, j int) bool {
		if timeline[i].OccurredAt.Equal(timeline[j].OccurredAt) {
			return timeline[i].ID < timeline[j].ID
		}
		return timeline[i].OccurredAt.After(timeline[j].OccurredAt)
	})
	if len(timeline) > limit {
		timeline = timeline[:limit]
	}
	if timeline == nil {
		timeline = []DeviceTimelineEvent{}
	}
	return timeline, nil
}

// RecordDeviceCheckIn persists a field QR/manual inventory check-in into audit_logs
// so it surfaces both in the device lifecycle timeline and compliance audit exports.
func (s *PGStore) RecordDeviceCheckIn(ctx context.Context, deviceID, actor, condition, note, source string, verifiedU *int) (DeviceTimelineEvent, error) {
	diff := map[string]any{
		"condition": condition,
		"source":    source,
	}
	if note != "" {
		diff["note"] = note
	}
	if verifiedU != nil && *verifiedU > 0 {
		diff["verified_u"] = *verifiedU
	}
	b, _ := json.Marshal(diff)
	var id int64
	var occurredAt time.Time
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
		VALUES ($1, 'field_check_in', 'device', $2, $3)
		RETURNING id, occurred_at`,
		actor, deviceID, b,
	).Scan(&id, &occurredAt)
	if err != nil {
		return DeviceTimelineEvent{}, err
	}
	label, sev := checkInConditionMeta(condition)
	return DeviceTimelineEvent{
		ID:         fmt.Sprintf("checkin-%d", id),
		Kind:       "checkin",
		Severity:   sev,
		Title:      "现场盘点打卡 · " + label,
		Detail:     note,
		Actor:      actor,
		Status:     condition,
		OccurredAt: occurredAt,
		Meta:       diff,
	}, nil
}

// RecordRackCheckIn persists a rack-level QR/manual field inventory check-in.
func (s *PGStore) RecordRackCheckIn(ctx context.Context, rackID, actor, condition, note, source string) (RackCheckInRecord, error) {
	diff := map[string]any{
		"condition": condition,
		"source":    source,
	}
	if note != "" {
		diff["note"] = note
	}
	b, _ := json.Marshal(diff)
	var id int64
	var occurredAt time.Time
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
		VALUES ($1, 'rack_check_in', 'rack', $2, $3)
		RETURNING id, occurred_at`,
		actor, rackID, b,
	).Scan(&id, &occurredAt)
	if err != nil {
		return RackCheckInRecord{}, err
	}
	return RackCheckInRecord{
		ID:         fmt.Sprintf("rack-checkin-%d", id),
		RackID:     rackID,
		Actor:      actor,
		Condition:  condition,
		Note:       note,
		Source:     source,
		OccurredAt: occurredAt,
	}, nil
}

// ListRackCheckIns returns recent rack-level field inventory check-in records.
func (s *PGStore) ListRackCheckIns(ctx context.Context, rackID string, limit int) ([]RackCheckInRecord, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, occurred_at, actor, diff
		FROM audit_logs
		WHERE entity_type = 'rack' AND entity_id = $1 AND action = 'rack_check_in'
		ORDER BY occurred_at DESC
		LIMIT $2`, rackID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RackCheckInRecord, 0, limit)
	for rows.Next() {
		var id int64
		var occurredAt time.Time
		var actor string
		var diffRaw []byte
		if err := rows.Scan(&id, &occurredAt, &actor, &diffRaw); err != nil {
			continue
		}
		var diff map[string]any
		_ = json.Unmarshal(diffRaw, &diff)
		cond, _ := diff["condition"].(string)
		if cond == "" {
			cond = "ok"
		}
		note, _ := diff["note"].(string)
		source, _ := diff["source"].(string)
		out = append(out, RackCheckInRecord{
			ID:         fmt.Sprintf("rack-checkin-%d", id),
			RackID:     rackID,
			Actor:      actor,
			Condition:  cond,
			Note:       note,
			Source:     source,
			OccurredAt: occurredAt,
		})
	}
	return out, nil
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"dcim/internal/domain"

	"github.com/jackc/pgx/v5"
)

func (s *PGStore) ListEvents(ctx context.Context, deviceID, interfaceID, severity string, limit int) ([]domain.Event, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT e.id, e.occurred_at, e.resolved_at, e.location_id, e.device_id, COALESCE(d.name, ''),
		       e.interface_id, COALESCE(i.name, ''), e.event_type, e.severity, e.source, e.summary, e.detail, e.acked_by, e.acked_at,
		       e.dedup_key, e.hit_count, e.suppressed
		FROM events e
		LEFT JOIN devices d ON d.id = e.device_id
		LEFT JOIN interfaces i ON i.id = e.interface_id
		WHERE ($1 = '' OR e.device_id::text = $1)
		  AND ($2 = '' OR e.interface_id::text = $2)
		  AND ($3 = '' OR e.severity = $3)
		ORDER BY e.occurred_at DESC
		LIMIT $4`, deviceID, interfaceID, severity, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var ev domain.Event
		var detailRaw []byte
		if err := rows.Scan(&ev.ID, &ev.OccurredAt, &ev.ResolvedAt, &ev.LocationID, &ev.DeviceID, &ev.DeviceName,
			&ev.InterfaceID, &ev.IfName, &ev.EventType, &ev.Severity, &ev.Source, &ev.Summary, &detailRaw, &ev.AckedBy, &ev.AckedAt,
			&ev.DedupKey, &ev.HitCount, &ev.Suppressed); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(detailRaw, &ev.Detail)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *PGStore) InsertEvent(ctx context.Context, ev *domain.Event) error {
	return s.IngestEventWithEngine(ctx, ev)
}

// GetInterfaceRoomID returns the owning room_id for a given interface.
func (s *PGStore) GetInterfaceRoomID(ctx context.Context, ifID string) (string, error) {
	var roomID string
	err := s.Pool.QueryRow(ctx, `
		SELECT d.room_id::text
		FROM interfaces i
		JOIN devices d ON d.id = i.device_id
		WHERE i.id = $1`, ifID).Scan(&roomID)
	return roomID, err
}

// GetEventLocationID returns the room/location ID associated with an event (either direct location_id or via device_id).
func (s *PGStore) GetEventLocationID(ctx context.Context, eventID int64) (string, error) {
	var locID string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(e.location_id::text, d.room_id::text, '')
		FROM events e
		LEFT JOIN devices d ON d.id = e.device_id
		WHERE e.id = $1`, eventID).Scan(&locID)
	return locID, err
}

func (s *PGStore) AckEvent(ctx context.Context, eventID int64, user string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE events SET acked_by = $2, acked_at = now() WHERE id = $1`, eventID, user)
	return err
}

// ResolveEvent explicitly marks an alarm as resolved after the fault clears.
func (s *PGStore) ResolveEvent(ctx context.Context, eventID int64, user string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE events SET resolved_at = now(), acked_by = COALESCE(acked_by, $2), acked_at = COALESCE(acked_at, now()) WHERE id = $1`, eventID, user)
	return err
}

func (s *PGStore) CountRoomAlarms(ctx context.Context, rooms []string) (active, critical int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE e.severity='critical') FROM events e LEFT JOIN devices d ON d.id=e.device_id
 WHERE e.resolved_at IS NULL AND e.severity IN ('warning','critical') AND COALESCE(e.location_id,d.room_id)=ANY($1::uuid[])`, rooms).Scan(&active, &critical)
	return
}

func (s *PGStore) GetDashboardCounts(ctx context.Context) (domain.DashboardCounts, error) {
	var c domain.DashboardCounts
	err := s.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM locations WHERE type = 'city'),
			(SELECT count(*) FROM locations WHERE type = 'room'),
			(SELECT count(*) FROM racks),
			(SELECT count(*) FROM devices),
			(SELECT count(*) FROM devices WHERE status IN ('online','warning')),
			(SELECT count(*) FROM interfaces),
			(SELECT count(*) FROM events WHERE resolved_at IS NULL AND severity IN ('warning','critical')),
			(SELECT count(*) FROM events WHERE resolved_at IS NULL AND severity = 'critical'),
			(SELECT count(*) FROM collectors WHERE status = 'online'),
			(SELECT count(*) FROM collectors),
			(SELECT count(DISTINCT (d.rack_id,occupied.u))::int FROM devices d JOIN device_profiles p ON p.id=d.profile_id CROSS JOIN LATERAL generate_series(d.u_position,d.u_position+ceil(p.u_size)::int-1) AS occupied(u) WHERE d.rack_id IS NOT NULL AND d.mount_face IN ('front','rear')),
			(SELECT COALESCE(sum(u_height), 0)::int FROM racks),
			(SELECT COALESCE(sum(rated_power_w), 0)::int FROM racks)
	`).Scan(
		&c.CityCount, &c.RoomCount, &c.RackCount,
		&c.TotalDevices, &c.OnlineDevices, &c.TotalInterfaces,
		&c.ActiveAlerts, &c.CriticalAlerts,
		&c.CollectorOnline, &c.CollectorTotal,
		&c.UsedU, &c.TotalU, &c.RatedPowerW,
	)
	return c, err
}

func (s *PGStore) SetSimulatorState(ctx context.Context, key string, enabled bool, actor string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO simulator_state (state_key, enabled, updated_by, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (state_key) DO UPDATE SET enabled = EXCLUDED.enabled, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		key, enabled, actor)
	return err
}

func (s *PGStore) GetSimulatorState(ctx context.Context) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT state_key, enabled FROM simulator_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var k string
		var v bool
		if err := rows.Scan(&k, &v); err == nil {
			out[k] = v
		}
	}
	return out, rows.Err()
}

// ClaimUnnotifiedEvents atomically claims unnotified warning/critical events for Leader-only idempotent Webhook dispatch.
func (s *PGStore) ClaimUnnotifiedEvents(ctx context.Context, limit int) ([]domain.Event, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `
		WITH candidates AS (
 SELECT id FROM events pending WHERE notified_at IS NULL AND resolved_at IS NULL AND NOT suppressed AND severity IN ('warning','critical')
 AND NOT EXISTS (SELECT 1 FROM event_delivery_leases WHERE event_id=pending.id AND retry_at>now())
 ORDER BY occurred_at ASC LIMIT $1 FOR UPDATE SKIP LOCKED
 ), leases AS (
 INSERT INTO event_delivery_leases(event_id,retry_at) SELECT id, now()+interval '30 seconds' FROM candidates
 ON CONFLICT (event_id) DO UPDATE SET retry_at=excluded.retry_at,attempt=gen_random_uuid() WHERE event_delivery_leases.retry_at<=now()
 RETURNING event_id,attempt)
 SELECT e.id,e.occurred_at,e.event_type,e.severity,e.source,e.summary,e.device_name,e.if_name,leases.attempt::text FROM leases JOIN events e ON e.id=leases.event_id`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var ev domain.Event
		if err := rows.Scan(&ev.ID, &ev.OccurredAt, &ev.EventType, &ev.Severity, &ev.Source, &ev.Summary, &ev.DeviceName, &ev.IfName, &ev.DeliveryAttempt); err != nil {
			return nil, err
		} else {
			out = append(out, ev)
		}
	}
	return out, rows.Err()
}

func (s *PGStore) ConfirmDelivery(ctx context.Context, event *domain.Event) error {
	_, err := s.Pool.Exec(ctx, `WITH confirmed AS (DELETE FROM event_delivery_leases WHERE event_id=$1 AND attempt=$2 RETURNING event_id)
 UPDATE events SET notified_at=now() FROM confirmed WHERE id=confirmed.event_id AND severity=$3`, event.ID, event.DeliveryAttempt, event.Severity)
	return err
}

func (s *PGStore) ResolveDrillEvents(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE events SET resolved_at = now() WHERE source = 'simulator_drill' AND resolved_at IS NULL`)
	return err
}

func (s *PGStore) ListConfigSnapshots(ctx context.Context, deviceID string) ([]domain.ConfigSnapshot, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, device_id, version_ref, captured_at, source, checksum, content, diff_summary
		FROM config_snapshots WHERE device_id = $1 ORDER BY captured_at DESC LIMIT 20`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ConfigSnapshot
	for rows.Next() {
		var c domain.ConfigSnapshot
		if err := rows.Scan(&c.ID, &c.DeviceID, &c.VersionRef, &c.CapturedAt, &c.Source, &c.Checksum, &c.Content, &c.DiffSummary); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) InsertConfigSnapshot(ctx context.Context, snap domain.ConfigSnapshot) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO config_snapshots (device_id, version_ref, captured_at, source, checksum, content, diff_summary)
		VALUES ($1, $2, COALESCE(NULLIF($3, '0001-01-01T00:00:00Z'::timestamptz), now()), $4, $5, $6, $7)`,
		snap.DeviceID, snap.VersionRef, snap.CapturedAt, snap.Source, snap.Checksum, snap.Content, snap.DiffSummary)
	return err
}

func (s *PGStore) ListCollectors(ctx context.Context) ([]domain.Collector, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, location_id, code, name, mode, ha_role, status, version, last_heartbeat, config_hash, attrs
		FROM collectors ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Collector
	for rows.Next() {
		var c domain.Collector
		var attrsRaw []byte
		if err := rows.Scan(&c.ID, &c.LocationID, &c.Code, &c.Name, &c.Mode, &c.HARole, &c.Status, &c.Version, &c.LastHeartbeat, &c.ConfigHash, &attrsRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(attrsRaw, &c.Attrs)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) GetUserByUsername(ctx context.Context, username string) (*domain.User, error) {
	var u domain.User
	err := s.Pool.QueryRow(ctx, `
		SELECT id, username, password_hash, display_name, role, vendor_id, notify_phone, is_active, created_at
		FROM users WHERE username = $1`, username).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Role, &u.VendorID, &u.NotifyPhone, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	scopes, _ := s.GetUserSiteScopes(ctx, u.ID)
	u.SiteScopes = scopes
	return &u, nil
}

// --- Multi-Node HA & Peer Health Check Queries ---

func (s *PGStore) UpsertClusterNode(ctx context.Context, n domain.ClusterNode) error {
	attrsJSON, _ := json.Marshal(n.Attrs)
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO cluster_nodes (node_id, advertise_url, role, status, version, started_at, last_heartbeat, pg_ok, vm_ok, nats_ok, goroutines, mem_alloc_mb, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,now(),$7,$8,$9,$10,$11,$12)
		ON CONFLICT (node_id) DO UPDATE SET
			advertise_url = EXCLUDED.advertise_url,
			role = EXCLUDED.role,
			status = EXCLUDED.status,
			last_heartbeat = now(),
			pg_ok = EXCLUDED.pg_ok,
			vm_ok = EXCLUDED.vm_ok,
			nats_ok = EXCLUDED.nats_ok,
			goroutines = EXCLUDED.goroutines,
			mem_alloc_mb = EXCLUDED.mem_alloc_mb,
			attrs = EXCLUDED.attrs`,
		n.NodeID, n.AdvertiseURL, n.Role, n.Status, n.Version, n.StartedAt,
		n.PgOK, n.VmOK, n.NatsOK, n.Goroutines, n.MemAllocMB, attrsJSON)
	return err
}

func (s *PGStore) TryAcquireOrRenewLease(ctx context.Context, leaseKey, nodeID string, ttl time.Duration) (bool, int64, string, error) {
	var holder string
	var term int64
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO cluster_leases (lease_key, holder_node_id, acquired_at, expires_at, term)
		VALUES ($1, $2, now(), now() + $3::interval, 1)
		ON CONFLICT (lease_key) DO UPDATE SET
			holder_node_id = CASE
				WHEN cluster_leases.holder_node_id = $2 OR cluster_leases.expires_at < now() THEN $2
				ELSE cluster_leases.holder_node_id
			END,
			acquired_at = CASE
				WHEN cluster_leases.holder_node_id <> $2 AND cluster_leases.expires_at < now() THEN now()
				ELSE cluster_leases.acquired_at
			END,
			expires_at = CASE
				WHEN cluster_leases.holder_node_id = $2 OR cluster_leases.expires_at < now() THEN now() + $3::interval
				ELSE cluster_leases.expires_at
			END,
			term = CASE
				WHEN cluster_leases.holder_node_id <> $2 AND cluster_leases.expires_at < now() THEN cluster_leases.term + 1
				ELSE cluster_leases.term
			END
		RETURNING holder_node_id, term`,
		leaseKey, nodeID, fmt.Sprintf("%d milliseconds", ttl.Milliseconds())).Scan(&holder, &term)
	if err != nil {
		return false, 0, "", err
	}
	return holder == nodeID, term, holder, nil
}

func (s *PGStore) UpsertPeerCheck(ctx context.Context, chk domain.PeerCheck) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO cluster_peer_checks (from_node, to_node, status, rtt_ms, clock_skew_ms, fail_streak, error_message, checked_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,now())
		ON CONFLICT (from_node, to_node) DO UPDATE SET
			status = EXCLUDED.status,
			rtt_ms = EXCLUDED.rtt_ms,
			clock_skew_ms = EXCLUDED.clock_skew_ms,
			fail_streak = EXCLUDED.fail_streak,
			error_message = EXCLUDED.error_message,
			checked_at = now()`,
		chk.FromNode, chk.ToNode, chk.Status, chk.RTTMs, chk.ClockSkewMs, chk.FailStreak, chk.ErrorMessage)
	return err
}

func (s *PGStore) MarkStaleNodesUnreachable(ctx context.Context, staleAfter time.Duration) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		UPDATE cluster_nodes
		SET status = 'unreachable', role = 'follower'
		WHERE last_heartbeat < now() - $1::interval AND status <> 'unreachable'
		RETURNING node_id`, fmt.Sprintf("%d milliseconds", staleAfter.Milliseconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func (s *PGStore) GetClusterStatus(ctx context.Context, selfNodeID string) (*domain.ClusterStatus, error) {
	st := &domain.ClusterStatus{SelfNodeID: selfNodeID}

	rows, err := s.Pool.Query(ctx, `
		SELECT node_id, advertise_url, role, status, version, started_at, last_heartbeat, pg_ok, vm_ok, nats_ok, goroutines, mem_alloc_mb, attrs
		FROM cluster_nodes ORDER BY node_id`)
	if err != nil {
		return nil, err
	}
	healthyCnt := 0
	for rows.Next() {
		var n domain.ClusterNode
		var attrsRaw []byte
		if err := rows.Scan(&n.NodeID, &n.AdvertiseURL, &n.Role, &n.Status, &n.Version, &n.StartedAt, &n.LastHeartbeat,
			&n.PgOK, &n.VmOK, &n.NatsOK, &n.Goroutines, &n.MemAllocMB, &attrsRaw); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal(attrsRaw, &n.Attrs)
		if n.Status == "healthy" {
			healthyCnt++
		}
		if n.Role == "leader" && n.Status != "unreachable" {
			st.LeaderNode = n.NodeID
		}
		st.Nodes = append(st.Nodes, n)
	}
	rows.Close()
	st.QuorumOK = len(st.Nodes) > 0 && healthyCnt*2 > len(st.Nodes)

	pRows, err := s.Pool.Query(ctx, `
		SELECT from_node, to_node, status, rtt_ms, clock_skew_ms, fail_streak, error_message, checked_at
		FROM cluster_peer_checks ORDER BY from_node, to_node`)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if pRows != nil {
		for pRows.Next() {
			var p domain.PeerCheck
			if err := pRows.Scan(&p.FromNode, &p.ToNode, &p.Status, &p.RTTMs, &p.ClockSkewMs, &p.FailStreak, &p.ErrorMessage, &p.CheckedAt); err == nil {
				st.PeerChecks = append(st.PeerChecks, p)
			}
		}
		pRows.Close()
	}

	lRows, err := s.Pool.Query(ctx, `SELECT lease_key, holder_node_id, acquired_at, expires_at, term FROM cluster_leases ORDER BY lease_key`)
	if err == nil {
		for lRows.Next() {
			var l domain.ClusterLease
			if err := lRows.Scan(&l.LeaseKey, &l.HolderNodeID, &l.AcquiredAt, &l.ExpiresAt, &l.Term); err == nil {
				st.Leases = append(st.Leases, l)
				if l.LeaseKey == "control-plane-leader" && st.LeaderNode == "" {
					st.LeaderNode = l.HolderNodeID
				}
			}
		}
		lRows.Close()
	}
	return st, nil
}

// MaskSecrets recursively redacts sensitive credentials at any nesting depth before sending to API consumers.

func (s *PGStore) DeliveryStillValid(ctx context.Context, event *domain.Event) (bool, error) {
	var valid bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM events e JOIN event_delivery_leases l ON e.id=l.event_id
 WHERE e.id=$1 AND l.attempt=$2 AND e.severity=$3 AND e.resolved_at IS NULL AND NOT e.suppressed AND e.notified_at IS NULL)`, event.ID, event.DeliveryAttempt, event.Severity).Scan(&valid)
	return valid, err
}

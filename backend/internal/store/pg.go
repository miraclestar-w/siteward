package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct {
	Pool *pgxpool.Pool
}

func NewPGStore(ctx context.Context, dsn string) (*PGStore, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	maxConns := int32(32)
	if raw := strings.TrimSpace(os.Getenv("PG_MAX_CONNS")); raw != "" {
		if v, convErr := strconv.Atoi(raw); convErr == nil && v >= 8 && v <= 200 {
			maxConns = int32(v)
		}
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect pg: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping pg: %w", err)
	}
	return &PGStore{Pool: pool}, nil
}

// RunScaleMaintenance ensures future monthly partitions exist on events_archive & audit_logs_archive
// and rotates aged resolved events (>30d) and audit records (>90d) out of hot operational tables.
func (s *PGStore) RunScaleMaintenance(ctx context.Context) (eventsArchived, auditArchived int64, err error) {
	if _, err = s.Pool.Exec(ctx, `SELECT ensure_monthly_partitions(3)`); err != nil {
		return 0, 0, fmt.Errorf("ensure_monthly_partitions: %w", err)
	}
	if evCnt, evErr := s.ArchiveOldResolvedEvents(ctx, 30); evErr == nil {
		eventsArchived = evCnt
	}
	cutoffAudit := time.Now().AddDate(0, 0, -90)
	if tag, aErr := s.Pool.Exec(ctx, `
		WITH moved AS (
			DELETE FROM audit_logs WHERE occurred_at < $1 RETURNING *
		)
		INSERT INTO audit_logs_archive SELECT * FROM moved ON CONFLICT (id, occurred_at) DO NOTHING`, cutoffAudit); aErr == nil {
		auditArchived = tag.RowsAffected()
	}
	return eventsArchived, auditArchived, nil
}

func (s *PGStore) Close() { s.Pool.Close() }

func (s *PGStore) Ping(ctx context.Context) error { return s.Pool.Ping(ctx) }

func (s *PGStore) ApplyMigrationFile(ctx context.Context, path string) error {
	sqlBytes, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", path, err)
	}
	_, err = s.Pool.Exec(ctx, string(sqlBytes))
	if err != nil {
		return fmt.Errorf("exec migration: %w", err)
	}
	return nil
}

// DefaultMigrationFiles defines the canonical ordered SQL migration sequence shared by server startup and live tests.
var DefaultMigrationFiles = []string{
	"001_init.sql",
	"002_governance.sql",
	"003_enhancements.sql",
	"004_security_devices.sql",
	"005_infra_ap_ac_odf_ups_bat.sql",
	"006_governance_v2.sql",
	"007_wiki_knowledge.sql",
	"008_wiki_page_versions.sql",
	"009_partition_and_scale.sql",
	"010_wiki_manual_edit.sql",
	"011_grafana_governance_features.sql",
	"012_multi_channel_webhooks.sql",
}

// RunMigrations acquires a dedicated single connection for pg_advisory_lock so session locks
// always unlock on the exact same connection, and records applied versions in schema_migrations.
func (s *PGStore) RunMigrations(ctx context.Context, migrationsDir string, files []string) error {
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(7042001)`); err != nil {
		return fmt.Errorf("advisory lock failed: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(7042001)`)
	}()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}

	for _, name := range files {
		var already bool
		_ = conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&already)
		if already {
			continue
		}
		migPath := filepath.Join(migrationsDir, name)
		if _, statErr := os.Stat(migPath); statErr != nil {
			continue
		}
		sqlBytes, err := os.ReadFile(migPath)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT (version) DO NOTHING`, name); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *PGStore) SyncProfiles(ctx context.Context, profiles []domain.DeviceProfile) error {
	for _, p := range profiles {
		specsJSON, _ := json.Marshal(p.Specs)
		portsJSON, _ := json.Marshal(p.PortLayout)
		tplJSON, _ := json.Marshal(p.CollectTemplate)
		schemaJSON, _ := json.Marshal(p.CustomSchema)
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO device_profiles (slug, category, vendor, model, u_size, is_full_depth, rated_power_w, specs, front_image_url, rear_image_url, port_layout, collect_template, custom_schema)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (slug) DO UPDATE SET
				category = EXCLUDED.category,
				vendor = EXCLUDED.vendor,
				model = EXCLUDED.model,
				u_size = EXCLUDED.u_size,
				is_full_depth = EXCLUDED.is_full_depth,
				rated_power_w = EXCLUDED.rated_power_w,
				specs = EXCLUDED.specs,
				front_image_url = EXCLUDED.front_image_url,
				rear_image_url = EXCLUDED.rear_image_url,
				port_layout = EXCLUDED.port_layout,
				collect_template = EXCLUDED.collect_template,
				custom_schema = EXCLUDED.custom_schema
		`, p.Slug, p.Category, p.Vendor, p.Model, p.USize, p.IsFullDepth, p.RatedPowerW,
			specsJSON, p.FrontImageURL, p.RearImageURL, portsJSON, tplJSON, schemaJSON)
		if err != nil {
			return fmt.Errorf("sync profile %s: %w", p.Slug, err)
		}
	}
	return nil
}

func (s *PGStore) ListProfiles(ctx context.Context) ([]domain.DeviceProfile, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, slug, category, vendor, model, u_size, is_full_depth, rated_power_w,
		       specs, front_image_url, rear_image_url, port_layout, collect_template, custom_schema
		FROM device_profiles ORDER BY category, vendor, model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DeviceProfile
	for rows.Next() {
		var p domain.DeviceProfile
		var specsRaw, portsRaw, tplRaw, schemaRaw []byte
		if err := rows.Scan(&p.ID, &p.Slug, &p.Category, &p.Vendor, &p.Model, &p.USize, &p.IsFullDepth,
			&p.RatedPowerW, &specsRaw, &p.FrontImageURL, &p.RearImageURL, &portsRaw, &tplRaw, &schemaRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(specsRaw, &p.Specs)
		_ = json.Unmarshal(portsRaw, &p.PortLayout)
		_ = json.Unmarshal(tplRaw, &p.CollectTemplate)
		_ = json.Unmarshal(schemaRaw, &p.CustomSchema)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) ListLocationsTree(ctx context.Context) ([]*domain.Location, []*domain.Location, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id, l.parent_id, l.type, l.code, l.name, l.geo_lat, l.geo_lng, l.floorplan_cfg, l.attrs,
		       (SELECT count(*) FROM racks r WHERE r.room_id = l.id) AS rack_cnt,
		       (SELECT count(*) FROM devices d WHERE d.room_id = l.id) AS dev_cnt,
		       (SELECT count(*) FROM events e WHERE e.location_id = l.id AND e.resolved_at IS NULL AND e.severity IN ('warning','critical')) AS alert_cnt
		FROM locations l ORDER BY l.type, l.code`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	byID := make(map[string]*domain.Location)
	var all []*domain.Location
	for rows.Next() {
		loc := &domain.Location{}
		var fpRaw, attrsRaw []byte
		if err := rows.Scan(&loc.ID, &loc.ParentID, &loc.Type, &loc.Code, &loc.Name,
			&loc.GeoLat, &loc.GeoLng, &fpRaw, &attrsRaw, &loc.RackCount, &loc.DeviceCount, &loc.AlertCount); err != nil {
			return nil, nil, err
		}
		_ = json.Unmarshal(fpRaw, &loc.FloorplanCfg)
		_ = json.Unmarshal(attrsRaw, &loc.Attrs)
		byID[loc.ID] = loc
		all = append(all, loc)
	}
	var roots, rooms []*domain.Location
	for _, loc := range all {
		if loc.Type == "room" {
			rooms = append(rooms, loc)
		}
		if loc.ParentID != nil {
			if p, ok := byID[*loc.ParentID]; ok {
				p.Children = append(p.Children, loc)
				continue
			}
		}
		roots = append(roots, loc)
	}
	return roots, rooms, rows.Err()
}

func (s *PGStore) ListRacks(ctx context.Context, roomID string) ([]domain.Rack, error) {
	query := `
		SELECT r.id, r.room_id, r.code, r.name, r.u_height, r.width_mm, r.depth_mm, r.rated_power_w,
		       r.pos_x, r.pos_y, r.pos_z, r.rotation_deg, r.attrs
		FROM racks r`
	args := []any{}
	if roomID != "" {
		query += ` WHERE r.room_id = $1`
		args = append(args, roomID)
	}
	query += ` ORDER BY r.code`

	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var racks []domain.Rack
	rackIdx := make(map[string]int)
	for rows.Next() {
		var r domain.Rack
		var attrsRaw []byte
		if err := rows.Scan(&r.ID, &r.RoomID, &r.Code, &r.Name, &r.UHeight, &r.WidthMM, &r.DepthMM,
			&r.RatedPowerW, &r.PosX, &r.PosY, &r.PosZ, &r.RotationDeg, &attrsRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(attrsRaw, &r.Attrs)
		rackIdx[r.ID] = len(racks)
		racks = append(racks, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	devs, err := s.ListDevices(ctx, roomID, "")
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		if d.RackID == nil {
			continue
		}
		if idx, ok := rackIdx[*d.RackID]; ok {
			racks[idx].Devices = append(racks[idx].Devices, d)
			racks[idx].DeviceCount++
			racks[idx].UsedU += int(d.USize)
			racks[idx].EstPowerW += int(float64(d.RatedPowerW) * 0.45)
		}
	}
	return racks, nil
}

func (s *PGStore) ListDevices(ctx context.Context, roomID, rackID string) ([]domain.Device, error) {
	return s.listDevices(ctx, roomID, rackID, true)
}

// ListDevicesRawForPoller returns devices with unmasked ProtocolCfg strictly for internal SNMP/SSH pollers.
// Never pass the returned slice directly to external API responses.
func (s *PGStore) ListDevicesRawForPoller(ctx context.Context) ([]domain.Device, error) {
	return s.listDevices(ctx, "", "", false)
}

func (s *PGStore) listDevices(ctx context.Context, roomID, rackID string, maskSecrets bool) ([]domain.Device, error) {
	query := `
		SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y,
		       d.profile_id, p.slug, p.category, p.vendor, p.model, p.u_size, p.rated_power_w, p.front_image_url,
		       d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.protocol_cfg, d.status, d.version, d.attrs, d.updated_at
		FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE ($1 = '' OR d.room_id::text = $1)
		  AND ($2 = '' OR d.rack_id::text = $2)
		ORDER BY d.u_position DESC NULLS LAST, d.name`
	rows, err := s.Pool.Query(ctx, query, roomID, rackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Device
	for rows.Next() {
		var d domain.Device
		var protoRaw, attrsRaw []byte
		if err := rows.Scan(&d.ID, &d.RoomID, &d.RackID, &d.UPosition, &d.MountFace, &d.RoomPosX, &d.RoomPosY,
			&d.ProfileID, &d.ProfileSlug, &d.Category, &d.Vendor, &d.Model, &d.USize, &d.RatedPowerW, &d.FrontImageURL,
			&d.CollectorID, &d.Name, &d.AssetTag, &d.SerialNumber, &d.MgmtIP, &protoRaw, &d.Status, &d.Version, &attrsRaw, &d.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(protoRaw, &d.ProtocolCfg)
		_ = json.Unmarshal(attrsRaw, &d.Attrs)
		if maskSecrets {
			MaskSecrets(d.ProtocolCfg)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) GetDeviceDetail(ctx context.Context, deviceID string) (*domain.Device, error) {
	var d domain.Device
	var p domain.DeviceProfile
	var protoRaw, attrsRaw, specsRaw, portsRaw, tplRaw, schemaRaw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y,
		       d.profile_id, d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.protocol_cfg, d.status, d.version, d.attrs, d.updated_at,
		       p.id, p.slug, p.category, p.vendor, p.model, p.u_size, p.is_full_depth, p.rated_power_w,
		       p.specs, p.front_image_url, p.rear_image_url, p.port_layout, p.collect_template, p.custom_schema
		FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE d.id = $1`, deviceID).Scan(
		&d.ID, &d.RoomID, &d.RackID, &d.UPosition, &d.MountFace, &d.RoomPosX, &d.RoomPosY,
		&d.ProfileID, &d.CollectorID, &d.Name, &d.AssetTag, &d.SerialNumber, &d.MgmtIP, &protoRaw, &d.Status, &d.Version, &attrsRaw, &d.UpdatedAt,
		&p.ID, &p.Slug, &p.Category, &p.Vendor, &p.Model, &p.USize, &p.IsFullDepth, &p.RatedPowerW,
		&specsRaw, &p.FrontImageURL, &p.RearImageURL, &portsRaw, &tplRaw, &schemaRaw,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(protoRaw, &d.ProtocolCfg)
	_ = json.Unmarshal(attrsRaw, &d.Attrs)
	_ = json.Unmarshal(specsRaw, &p.Specs)
	_ = json.Unmarshal(portsRaw, &p.PortLayout)
	_ = json.Unmarshal(tplRaw, &p.CollectTemplate)
	_ = json.Unmarshal(schemaRaw, &p.CustomSchema)
	MaskSecrets(d.ProtocolCfg)

	d.ProfileSlug = p.Slug
	d.Category = p.Category
	d.Vendor = p.Vendor
	d.Model = p.Model
	d.USize = p.USize
	d.RatedPowerW = p.RatedPowerW
	d.FrontImageURL = p.FrontImageURL
	d.Profile = &p

	ifaces, err := s.ListInterfaces(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	d.Interfaces = ifaces
	return &d, nil
}

// GetDeviceProtocolConfigRaw fetches unmasked protocol_cfg strictly for server-side Poller / Read-only SSH calls.
func (s *PGStore) GetDeviceProtocolConfigRaw(ctx context.Context, deviceID string) (domain.JSONMap, error) {
	var raw []byte
	if err := s.Pool.QueryRow(ctx, `SELECT protocol_cfg FROM devices WHERE id = $1`, deviceID).Scan(&raw); err != nil {
		return nil, err
	}
	out := make(domain.JSONMap)
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

// UpdateDevice performs safe partial PATCH (pointer fields + JSONB merge + optimistic version lock + audit log).
func (s *PGStore) UpdateDevice(ctx context.Context, deviceID, actor string, patch domain.DevicePatch) error {
	var attrsBytes []byte
	if patch.Attrs != nil {
		attrsBytes, _ = json.Marshal(patch.Attrs)
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE devices
		SET name = COALESCE($2, name),
		    asset_tag = COALESCE($3, asset_tag),
		    mgmt_ip = COALESCE($4, mgmt_ip),
		    u_position = COALESCE($5, u_position),
		    attrs = CASE WHEN $6::jsonb IS NOT NULL THEN COALESCE(attrs, '{}'::jsonb) || $6::jsonb ELSE attrs END,
		    rack_id = CASE WHEN $8::text IS NULL THEN rack_id WHEN $8::text = '' THEN NULL ELSE $8::uuid END,
		    mount_face = COALESCE($9, mount_face),
		    serial_number = COALESCE($10, serial_number),
		    status = COALESCE($11, status),
		    room_pos_x = COALESCE($12, room_pos_x),
		    room_pos_y = COALESCE($13, room_pos_y),
		    version = version + 1,
		    updated_at = now()
		WHERE id = $1
		  AND ($7::int IS NULL OR version = $7)`,
		deviceID, patch.Name, patch.AssetTag, patch.MgmtIP, patch.UPosition, attrsBytes, patch.ExpectedVersion,
		patch.RackID, patch.MountFace, patch.SerialNumber, patch.Status, patch.RoomPosX, patch.RoomPosY)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("device not found or version conflict")
	}
	diffJSON, _ := json.Marshal(patch)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
		VALUES ($1, 'update', 'device', $2, $3)`, actor, deviceID, diffJSON)
	return nil
}

func (s *PGStore) ListInterfaces(ctx context.Context, deviceID string) ([]domain.Interface, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.device_id, i.name, i.if_index, i.port_category, i.speed_mbps, i.admin_status, i.oper_status,
		       i.mac_address, i.ip_addresses, i.vlan_info, i.description, i.peer_interface_id, i.peer_label,
		       COALESCE(pd.id::text, cb_dev.id::text), COALESCE(pd.name, cb_dev.name, ''), COALESCE(pd.mgmt_ip, cb_dev.mgmt_ip, ''),
		       COALESCE(pprof.model, cb_prof.model, ''), COALESCE(pi.name, cb_port.name, ''),
		       i.cable_type, i.cable_color, i.attrs
		FROM interfaces i
		LEFT JOIN interfaces pi ON pi.id = i.peer_interface_id
		LEFT JOIN devices pd ON pd.id = pi.device_id
		LEFT JOIN device_profiles pprof ON pprof.id = pd.profile_id
		LEFT JOIN LATERAL (
			SELECT
				CASE WHEN c.a_device_id = i.device_id THEN c.b_device_id ELSE c.a_device_id END AS other_dev_id,
				CASE WHEN c.a_device_id = i.device_id THEN c.b_port_name ELSE c.a_port_name END AS name
			FROM cables c
			WHERE (c.a_device_id = i.device_id AND c.a_port_name = i.name)
			   OR (c.b_device_id = i.device_id AND c.b_port_name = i.name)
			LIMIT 1
		) cb_port ON i.peer_interface_id IS NULL
		LEFT JOIN devices cb_dev ON cb_dev.id = cb_port.other_dev_id
		LEFT JOIN device_profiles cb_prof ON cb_prof.id = cb_dev.profile_id
		WHERE ($1 = '' OR i.device_id::text = $1)
		ORDER BY i.if_index, i.name`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Interface
	for rows.Next() {
		var i domain.Interface
		var ipsRaw, vlanRaw, attrsRaw []byte
		if err := rows.Scan(&i.ID, &i.DeviceID, &i.Name, &i.IfIndex, &i.PortCategory, &i.SpeedMbps,
			&i.AdminStatus, &i.OperStatus, &i.MacAddress, &ipsRaw, &vlanRaw, &i.Description,
			&i.PeerInterfaceID, &i.PeerLabel,
			&i.PeerDeviceID, &i.PeerDeviceName, &i.PeerDeviceIP, &i.PeerDeviceModel, &i.PeerPortName,
			&i.CableType, &i.CableColor, &attrsRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(ipsRaw, &i.IPAddresses)
		_ = json.Unmarshal(vlanRaw, &i.VLANInfo)
		_ = json.Unmarshal(attrsRaw, &i.Attrs)
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateInterface(ctx context.Context, ifID, actor string, patch domain.InterfacePatch) error {
	var attrsBytes []byte
	if patch.Attrs != nil {
		attrsBytes, _ = json.Marshal(patch.Attrs)
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE interfaces
		SET description = COALESCE($2, description),
		    peer_label = COALESCE($3, peer_label),
		    admin_status = COALESCE($4, admin_status),
		    attrs = CASE WHEN $5::jsonb IS NOT NULL THEN COALESCE(attrs, '{}'::jsonb) || $5::jsonb ELSE attrs END
		WHERE id = $1`, ifID, patch.Description, patch.PeerLabel, patch.AdminStatus, attrsBytes)
	if err == nil {
		diffJSON, _ := json.Marshal(patch)
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
			VALUES ($1, 'update', 'interface', $2, $3)`, actor, ifID, diffJSON)
	}
	return err
}

func (s *PGStore) GetInterfaceByID(ctx context.Context, ifID string) (*domain.Interface, error) {
	var i domain.Interface
	var ipsRaw, vlanRaw, attrsRaw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT i.id, i.device_id, i.name, i.if_index, i.port_category, i.speed_mbps, i.admin_status, i.oper_status,
		       i.mac_address, i.ip_addresses, i.vlan_info, i.description, i.peer_interface_id, i.peer_label,
		       pd.id::text, COALESCE(pd.name, ''), COALESCE(pd.mgmt_ip, ''), COALESCE(pprof.model, ''), COALESCE(pi.name, ''),
		       i.cable_type, i.cable_color, i.attrs
		FROM interfaces i
		LEFT JOIN interfaces pi ON pi.id = i.peer_interface_id
		LEFT JOIN devices pd ON pd.id = pi.device_id
		LEFT JOIN device_profiles pprof ON pprof.id = pd.profile_id
		WHERE i.id = $1`, ifID).Scan(
		&i.ID, &i.DeviceID, &i.Name, &i.IfIndex, &i.PortCategory, &i.SpeedMbps,
		&i.AdminStatus, &i.OperStatus, &i.MacAddress, &ipsRaw, &vlanRaw, &i.Description,
		&i.PeerInterfaceID, &i.PeerLabel,
		&i.PeerDeviceID, &i.PeerDeviceName, &i.PeerDeviceIP, &i.PeerDeviceModel, &i.PeerPortName,
		&i.CableType, &i.CableColor, &attrsRaw)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(ipsRaw, &i.IPAddresses)
	_ = json.Unmarshal(vlanRaw, &i.VLANInfo)
	_ = json.Unmarshal(attrsRaw, &i.Attrs)
	return &i, nil
}

func (s *PGStore) UpdateInterfaceOperStatus(ctx context.Context, ifID, operStatus string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE interfaces SET oper_status = $2 WHERE id = $1`, ifID, operStatus)
	return err
}

func (s *PGStore) UpdateDeviceStatus(ctx context.Context, deviceID, status string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE devices SET status = $2, updated_at = now() WHERE id = $1`, deviceID, status)
	return err
}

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

// AckEvent records acknowledgement WITHOUT resolving an ongoing fault!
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
			(SELECT COALESCE(sum(p.u_size), 0)::int FROM devices d JOIN device_profiles p ON p.id = d.profile_id WHERE d.rack_id IS NOT NULL AND d.mount_face <> 'side'),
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
		WITH claimed AS (
			SELECT id FROM events
			WHERE notified_at IS NULL AND severity IN ('warning','critical') AND occurred_at > now() - interval '15 minutes'
			ORDER BY occurred_at ASC LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE events e SET notified_at = now()
		FROM claimed c WHERE e.id = c.id
		RETURNING e.id, e.occurred_at, e.event_type, e.severity, e.source, e.summary, e.device_name, e.if_name`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var ev domain.Event
		if err := rows.Scan(&ev.ID, &ev.OccurredAt, &ev.EventType, &ev.Severity, &ev.Source, &ev.Summary, &ev.DeviceName, &ev.IfName); err == nil {
			out = append(out, ev)
		}
	}
	return out, rows.Err()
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
	if err != nil && err != pgx.ErrNoRows {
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
func MaskSecrets(cfg domain.JSONMap) {
	if cfg == nil {
		return
	}
	maskMapAny(cfg)
}

func maskAny(v any) {
	switch nested := v.(type) {
	case map[string]any:
		maskMapAny(nested)
	case domain.JSONMap:
		maskMapAny(nested)
	case []any:
		for _, elem := range nested {
			maskAny(elem)
		}
	}
}

func maskMapAny(m map[string]any) {
	for k, v := range m {
		if isSensitiveKey(k) {
			m[k] = "******"
			continue
		}
		maskAny(v)
	}
}

func isSensitiveKey(k string) bool {
	low := strings.ToLower(strings.TrimSpace(k))
	switch low {
	case "community", "auth_pass", "priv_pass", "password", "ssh_password", "token", "secret", "api_key", "machine_token", "webhook_secret":
		return true
	}
	return strings.Contains(low, "password") || strings.Contains(low, "secret")
}

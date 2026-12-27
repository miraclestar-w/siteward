package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct {
	Pool            *pgxpool.Pool
	BackupUploadDir string
}

var errDatabasePurpose = errors.New("PostgreSQL database identity does not match the deployment purpose; verify the target and its database comment")

func NewPGStore(ctx context.Context, dsn string) (*PGStore, error) {
	marker := os.Getenv("TEST_PG_MARKER")
	name, err := disposableDatabaseName(dsn, marker)
	if os.Getenv("TEST_PG_DISPOSABLE") != "true" || err != nil {
		return nil, fmt.Errorf("disposable PostgreSQL requires an explicit _test database URL and an externally provisioned TEST_PG_MARKER")
	}
	pg, err := newPGStore(ctx, dsn, func(ctx context.Context, conn *pgx.Conn) error {
		actualName, actualMarker, err := readDatabaseIdentity(ctx, conn)
		if err != nil || actualName != name || actualMarker != "siteward:test:"+marker {
			return fmt.Errorf("disposable PostgreSQL database identity or marker does not match")
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("disposable PostgreSQL unavailable or its identity could not be verified")
	}
	return pg, nil
}

func disposableDatabaseName(dsn, marker string) (string, error) {
	addr, err := url.Parse(dsn)
	if err == nil && (addr.Scheme == "postgres" || addr.Scheme == "postgresql") && addr.Hostname() != "" && !strings.Contains(addr.Host, ",") {
		name := strings.TrimPrefix(addr.Path, "/")
		cfg, parseErr := pgxpool.ParseConfig(dsn)
		if parseErr == nil && len(name) > len("_test") && strings.HasSuffix(name, "_test") && !strings.Contains(name, "/") &&
			cfg.ConnConfig.Database == name && cfg.ConnConfig.Host == addr.Hostname() &&
			len(marker) >= 16 && strings.TrimSpace(marker) == marker {
			return name, nil
		}
	}
	return "", fmt.Errorf("invalid disposable PostgreSQL configuration")
}

func readDatabaseIdentity(ctx context.Context, conn *pgx.Conn) (name, marker string, err error) {
	err = conn.QueryRow(ctx, `SELECT pg_catalog.current_database(), COALESCE(pg_catalog.shobj_description(oid, 'pg_database'), '')
		FROM pg_catalog.pg_database WHERE datname = pg_catalog.current_database()`).Scan(&name, &marker)
	return name, marker, err
}

func NewPGStoreForPurpose(ctx context.Context, dsn, purpose string) (*PGStore, error) {
	switch purpose {
	case "development", "production", "demo":
	default:
		return nil, fmt.Errorf("invalid SITEWARD_DATABASE_PURPOSE: expected development, production or demo")
	}
	return newPGStore(ctx, dsn, func(ctx context.Context, conn *pgx.Conn) error {
		name, marker, err := readDatabaseIdentity(ctx, conn)
		if err != nil {
			return fmt.Errorf("could not read PostgreSQL database identity")
		}
		if !strings.HasSuffix(name, "_test") && (marker == "siteward:"+purpose || (purpose == "development" && marker == "")) {
			return nil
		}
		return errDatabasePurpose
	})
}

func newPGStore(ctx context.Context, dsn string, checkConnection func(context.Context, *pgx.Conn) error) (*PGStore, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL connection configuration")
	}
	maxConns := int32(32)
	if raw := strings.TrimSpace(os.Getenv("PG_MAX_CONNS")); raw != "" {
		if v, convErr := strconv.Atoi(raw); convErr == nil && v >= 8 && v <= 200 {
			maxConns = int32(v)
		}
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 4
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.AfterConnect = checkConnection
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("could not create PostgreSQL pool")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		if errors.Is(err, errDatabasePurpose) {
			return nil, errDatabasePurpose
		}
		return nil, fmt.Errorf("could not connect to PostgreSQL or verify its identity")
	}
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = filepath.Join("data", "uploads")
	}
	return &PGStore{Pool: pool, BackupUploadDir: uploadDir}, nil
}

// RunScaleMaintenance ensures future monthly partitions exist on events_archive & audit_logs_archive
// and rotates aged resolved events (>30d) and audit records (>90d) out of hot operational tables.
func (s *PGStore) RunScaleMaintenance(ctx context.Context) (eventsArchived, auditArchived int64, err error) {
	if _, err = s.Pool.Exec(ctx, `SELECT ensure_monthly_partitions(3)`); err != nil {
		return 0, 0, fmt.Errorf("ensure_monthly_partitions: %w", err)
	}
	if evCnt, evErr := s.ArchiveOldResolvedEvents(ctx, 30); evErr == nil {
		eventsArchived = evCnt
	} else {
		return 0, 0, fmt.Errorf("archive events: %w", evErr)
	}
	cutoffAudit := time.Now().AddDate(0, 0, -90)
	if tag, aErr := s.Pool.Exec(ctx, `
		WITH moved AS (
			DELETE FROM audit_logs WHERE occurred_at < $1 RETURNING *
		)
		INSERT INTO audit_logs_archive SELECT * FROM moved ON CONFLICT (id, occurred_at) DO NOTHING`, cutoffAudit); aErr == nil {
		auditArchived = tag.RowsAffected()
	} else {
		return eventsArchived, 0, fmt.Errorf("archive audit: %w", aErr)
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
	"013_enterprise_governance.sql",
	"014_sso_role_mapping.sql",
	"015_performance_indexes.sql",
	"016_api_tokens.sql",
	"017_user_token_revocation.sql",
	"018_device_profile_lifecycle.sql",
	"019_profile_form_factor_and_rack_weight.sql",
	"020_delivery_and_ha.sql",
	"021_rack_placement_guard.sql",
}

// RunMigrations acquires a dedicated single connection for pg_advisory_lock so session locks
// always unlock on the exact same connection, and records applied versions in schema_migrations.
func (s *PGStore) RunMigrations(ctx context.Context, migrationsDir string, files []string) error {
	scripts := make(map[string]string, len(files))
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if len(strings.TrimSpace(string(raw))) == 0 {
			return fmt.Errorf("empty migration %s", name)
		}
		scripts[name] = string(raw)
	}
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
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&already); err != nil {
			return fmt.Errorf("lookup migration %s: %w", name, err)
		}
		if already {
			continue
		}
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, scripts[name]); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name)
			return err
		})
		if err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *PGStore) SyncProfiles(ctx context.Context, profiles []domain.DeviceProfile) error {
	for _, p := range profiles {
		specsJSON, portsJSON, tplJSON, schemaJSON := marshalProfileJSONFields(p)
		airflow := p.Airflow
		if airflow == "" {
			airflow = "front_to_rear"
		}
		formFactor := p.FormFactor
		if formFactor == "" {
			formFactor = profile.DefaultFormFactor(p.Category, p.USize)
		}
		_, err := s.Pool.Exec(ctx, `
			INSERT INTO device_profiles (
				slug, category, vendor, model, u_size, form_factor, is_full_depth, rated_power_w,
				weight_kg, airflow, power_inputs, eos_date, eol_date,
				specs, front_image_url, rear_image_url, port_layout, collect_template, custom_schema,
				source, is_customized, updated_at
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,'builtin',FALSE,now())
			ON CONFLICT (slug) DO UPDATE SET
				category = EXCLUDED.category,
				vendor = EXCLUDED.vendor,
				model = EXCLUDED.model,
				u_size = EXCLUDED.u_size,
				form_factor = EXCLUDED.form_factor,
				is_full_depth = EXCLUDED.is_full_depth,
				rated_power_w = EXCLUDED.rated_power_w,
				weight_kg = EXCLUDED.weight_kg,
				airflow = EXCLUDED.airflow,
				power_inputs = EXCLUDED.power_inputs,
				eos_date = COALESCE(device_profiles.eos_date, EXCLUDED.eos_date),
				eol_date = COALESCE(device_profiles.eol_date, EXCLUDED.eol_date),
				specs = EXCLUDED.specs,
				front_image_url = EXCLUDED.front_image_url,
				rear_image_url = EXCLUDED.rear_image_url,
				port_layout = EXCLUDED.port_layout,
				collect_template = EXCLUDED.collect_template,
				custom_schema = EXCLUDED.custom_schema,
				updated_at = now()
			WHERE device_profiles.source = 'builtin' AND device_profiles.is_customized = FALSE
		`, p.Slug, p.Category, p.Vendor, p.Model, p.USize, formFactor, p.IsFullDepth, p.RatedPowerW,
			p.WeightKG, airflow, p.PowerInputs, nullableDateArg(p.EOSDate), nullableDateArg(p.EOLDate),
			specsJSON, p.FrontImageURL, p.RearImageURL, portsJSON, tplJSON, schemaJSON)
		if err != nil {
			return fmt.Errorf("sync profile %s: %w", p.Slug, err)
		}
	}
	return nil
}

func (s *PGStore) ListProfiles(ctx context.Context) ([]domain.DeviceProfile, error) {
	rows, err := s.Pool.Query(ctx, profileSelectSQL+` ORDER BY p.is_archived ASC, p.category, p.vendor, p.model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DeviceProfile
	for rows.Next() {
		p, err := scanDeviceProfileRow(rows)
		if err != nil {
			return nil, err
		}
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
		       COALESCE(r.max_load_kg, 1000)::float8, r.pos_x, r.pos_y, r.pos_z, r.rotation_deg, r.attrs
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
			&r.RatedPowerW, &r.MaxLoadKG, &r.PosX, &r.PosY, &r.PosZ, &r.RotationDeg, &attrsRaw); err != nil {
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
	occupied := map[string]map[int]struct{}{}
	for _, d := range devs {
		if d.RackID == nil {
			continue
		}
		if idx, ok := rackIdx[*d.RackID]; ok {
			racks[idx].Devices = append(racks[idx].Devices, d)
			racks[idx].DeviceCount++
			if occupied[*d.RackID] == nil {
				occupied[*d.RackID] = map[int]struct{}{}
			}
			if d.UPosition != nil && (d.MountFace == "front" || d.MountFace == "rear") {
				for u := *d.UPosition; u < *d.UPosition+int(math.Ceil(d.USize)); u++ {
					occupied[*d.RackID][u] = struct{}{}
				}
			}
			racks[idx].UsedU = len(occupied[*d.RackID])
			if d.Category != "ups" && d.Category != "pdu" && d.Category != "ups_battery" {
				racks[idx].EstPowerW += int(float64(d.RatedPowerW) * 0.45)
			}
			racks[idx].EstWeightKG += d.WeightKG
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
		       d.profile_id, p.slug, p.category, p.vendor, p.model, p.u_size, COALESCE(p.form_factor, 'rack'), p.is_full_depth,
		       p.rated_power_w, COALESCE(p.weight_kg, 0)::float8, COALESCE(p.power_inputs, 1),
		       p.eos_date, p.eol_date, COALESCE(p.front_image_url, ''), p.port_layout,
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
		var protoRaw, attrsRaw, portsRaw []byte
		var eosDate, eolDate *time.Time
		if err := rows.Scan(&d.ID, &d.RoomID, &d.RackID, &d.UPosition, &d.MountFace, &d.RoomPosX, &d.RoomPosY,
			&d.ProfileID, &d.ProfileSlug, &d.Category, &d.Vendor, &d.Model, &d.USize, &d.FormFactor, &d.IsFullDepth,
			&d.RatedPowerW, &d.WeightKG, &d.PowerInputs, &eosDate, &eolDate, &d.FrontImageURL, &portsRaw,
			&d.CollectorID, &d.Name, &d.AssetTag, &d.SerialNumber, &d.MgmtIP, &protoRaw, &d.Status, &d.Version, &attrsRaw, &d.UpdatedAt); err != nil {
			return nil, err
		}
		if eosDate != nil {
			ss := eosDate.Format("2006-01-02")
			d.EOSDate = &ss
		}
		if eolDate != nil {
			es := eolDate.Format("2006-01-02")
			d.EOLDate = &es
		}
		_ = json.Unmarshal(portsRaw, &d.PortLayout)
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
	var eosDate, eolDate *time.Time
	var profUpdatedAt *time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y,
		       d.profile_id, d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.protocol_cfg, d.status, d.version, d.attrs, d.updated_at,
		       p.id, p.slug, p.category, p.vendor, p.model, p.u_size, COALESCE(p.form_factor, 'rack'), p.is_full_depth, p.rated_power_w,
		       COALESCE(p.weight_kg, 0)::float8, COALESCE(p.airflow, 'front_to_rear'), COALESCE(p.power_inputs, 1),
		       p.eos_date, p.eol_date,
		       p.specs, COALESCE(p.front_image_url, ''), COALESCE(p.rear_image_url, ''),
		       p.port_layout, p.collect_template, p.custom_schema,
		       COALESCE(p.source, 'builtin'), COALESCE(p.is_customized, FALSE), COALESCE(p.is_archived, FALSE), p.updated_at
		FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE d.id = $1`, deviceID).Scan(
		&d.ID, &d.RoomID, &d.RackID, &d.UPosition, &d.MountFace, &d.RoomPosX, &d.RoomPosY,
		&d.ProfileID, &d.CollectorID, &d.Name, &d.AssetTag, &d.SerialNumber, &d.MgmtIP, &protoRaw, &d.Status, &d.Version, &attrsRaw, &d.UpdatedAt,
		&p.ID, &p.Slug, &p.Category, &p.Vendor, &p.Model, &p.USize, &p.FormFactor, &p.IsFullDepth, &p.RatedPowerW,
		&p.WeightKG, &p.Airflow, &p.PowerInputs, &eosDate, &eolDate,
		&specsRaw, &p.FrontImageURL, &p.RearImageURL, &portsRaw, &tplRaw, &schemaRaw,
		&p.Source, &p.IsCustomized, &p.IsArchived, &profUpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if eosDate != nil {
		s := eosDate.Format("2006-01-02")
		p.EOSDate = &s
	}
	if eolDate != nil {
		s := eolDate.Format("2006-01-02")
		p.EOLDate = &s
	}
	p.UpdatedAt = profUpdatedAt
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
	d.FormFactor = p.FormFactor
	d.IsFullDepth = p.IsFullDepth
	d.RatedPowerW = p.RatedPowerW
	d.WeightKG = p.WeightKG
	d.PowerInputs = p.PowerInputs
	d.EOSDate = p.EOSDate
	d.EOLDate = p.EOLDate
	d.FrontImageURL = p.FrontImageURL
	d.PortLayout = p.PortLayout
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
		    attrs = CASE WHEN $6::jsonb IS NOT NULL THEN jsonb_strip_nulls(COALESCE(attrs, '{}'::jsonb) || $6::jsonb) ELSE attrs END,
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
		    attrs = CASE WHEN $5::jsonb IS NOT NULL THEN jsonb_strip_nulls(COALESCE(attrs, '{}'::jsonb) || $5::jsonb) ELSE attrs END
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

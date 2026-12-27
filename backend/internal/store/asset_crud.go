package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func (s *PGStore) RecordAudit(ctx context.Context, actor, action, entityType, entityID string, diff any) {
	s.recordAudit(ctx, actor, action, entityType, entityID, diff)
}

func (s *PGStore) recordAudit(ctx context.Context, actor, action, entityType, entityID string, diff any) {
	raw, _ := json.Marshal(diff)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff)
		VALUES ($1,$2,$3,$4,$5)`, actor, action, entityType, entityID, raw)
}

// --- Locations / Rooms CRUD ---

func (s *PGStore) CreateLocation(ctx context.Context, actor string, loc *domain.Location) error {
	if loc.Type == "" {
		loc.Type = "room"
	}
	fpJSON, _ := json.Marshal(loc.FloorplanCfg)
	if len(fpJSON) == 0 || string(fpJSON) == "null" {
		fpJSON = []byte("{}")
	}
	attrsJSON, _ := json.Marshal(loc.Attrs)
	if len(attrsJSON) == 0 || string(attrsJSON) == "null" {
		attrsJSON = []byte("{}")
	}
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO locations (parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id`,
		loc.ParentID, loc.Type, strings.TrimSpace(loc.Code), strings.TrimSpace(loc.Name),
		loc.GeoLat, loc.GeoLng, fpJSON, attrsJSON).Scan(&loc.ID)
	if err != nil {
		return err
	}
	_ = s.SyncLocationLtreePaths(ctx)
	s.recordAudit(ctx, actor, "create", "location", loc.ID, loc)
	return nil
}

func (s *PGStore) UpdateLocation(ctx context.Context, id, actor string, patch domain.LocationPatch) error {
	var fpBytes, attrsBytes []byte
	if patch.FloorplanCfg != nil {
		fpBytes, _ = json.Marshal(patch.FloorplanCfg)
	}
	if patch.Attrs != nil {
		attrsBytes, _ = json.Marshal(patch.Attrs)
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE locations
		SET code = COALESCE($2, code),
		    name = COALESCE($3, name),
		    floorplan_cfg = CASE WHEN $4::jsonb IS NOT NULL THEN COALESCE(floorplan_cfg, '{}'::jsonb) || $4::jsonb ELSE floorplan_cfg END,
		    attrs = CASE WHEN $5::jsonb IS NOT NULL THEN jsonb_strip_nulls(COALESCE(attrs, '{}'::jsonb) || $5::jsonb) ELSE attrs END,
		    updated_at = now()
		WHERE id = $1`,
		id, patch.Code, patch.Name, fpBytes, attrsBytes)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("location not found")
	}
	if patch.Code != nil {
		_ = s.SyncLocationLtreePaths(ctx)
	}
	s.recordAudit(ctx, actor, "update", "location", id, patch)
	return nil
}

// --- Racks CRUD ---

func (s *PGStore) CreateRack(ctx context.Context, actor string, r *domain.Rack) error {
	if r.UHeight <= 0 {
		r.UHeight = 42
	}
	if r.WidthMM <= 0 {
		r.WidthMM = 600
	}
	if r.DepthMM <= 0 {
		r.DepthMM = 1000
	}
	if r.RatedPowerW <= 0 {
		r.RatedPowerW = 8000
	}
	if r.MaxLoadKG <= 0 {
		r.MaxLoadKG = 1000
	}
	attrsJSON, _ := json.Marshal(r.Attrs)
	if len(attrsJSON) == 0 || string(attrsJSON) == "null" {
		attrsJSON = []byte("{}")
	}
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO racks (room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, max_load_kg, pos_x, pos_y, pos_z, rotation_deg, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id`,
		r.RoomID, strings.TrimSpace(r.Code), strings.TrimSpace(r.Name),
		r.UHeight, r.WidthMM, r.DepthMM, r.RatedPowerW, r.MaxLoadKG, r.PosX, r.PosY, r.PosZ, r.RotationDeg, attrsJSON).Scan(&r.ID)
	if err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "create", "rack", r.ID, r)
	return nil
}

func (s *PGStore) UpdateRack(ctx context.Context, id, actor string, patch domain.RackPatch) error {
	var attrsBytes []byte
	if patch.Attrs != nil {
		attrsBytes, _ = json.Marshal(patch.Attrs)
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE racks
		SET code = COALESCE($2, code),
		    name = COALESCE($3, name),
		    u_height = COALESCE($4, u_height),
		    width_mm = COALESCE($5, width_mm),
		    depth_mm = COALESCE($6, depth_mm),
		    rated_power_w = COALESCE($7, rated_power_w),
		    max_load_kg = COALESCE($8, max_load_kg),
		    pos_x = COALESCE($9, pos_x),
		    pos_y = COALESCE($10, pos_y),
		    pos_z = COALESCE($11, pos_z),
		    rotation_deg = COALESCE($12, rotation_deg),
		    attrs = CASE WHEN $13::jsonb IS NOT NULL THEN jsonb_strip_nulls(COALESCE(attrs, '{}'::jsonb) || $13::jsonb) ELSE attrs END
		WHERE id = $1`,
		id, patch.Code, patch.Name, patch.UHeight, patch.WidthMM, patch.DepthMM, patch.RatedPowerW, patch.MaxLoadKG,
		patch.PosX, patch.PosY, patch.PosZ, patch.RotationDeg, attrsBytes)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rack not found")
	}
	s.recordAudit(ctx, actor, "update", "rack", id, patch)
	return nil
}

func (s *PGStore) DeleteRack(ctx context.Context, id, actor string) error {
	var devCnt int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE rack_id = $1`, id).Scan(&devCnt)
	if devCnt > 0 {
		return fmt.Errorf("机柜内仍有 %d 台设备，请先下架或迁移设备", devCnt)
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM racks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rack not found")
	}
	s.recordAudit(ctx, actor, "delete", "rack", id, map[string]any{"deleted": true})
	return nil
}

// --- Devices CRUD (auto-generates interfaces from profile port_layout) ---

func (s *PGStore) CreateDevice(ctx context.Context, actor string, d *domain.Device) error {
	if d.MountFace == "" {
		if d.RackID != nil && *d.RackID != "" {
			d.MountFace = "front"
		} else {
			d.MountFace = "room"
		}
	}
	if d.Status == "" {
		d.Status = "online"
	}
	protoJSON, _ := json.Marshal(d.ProtocolCfg)
	if len(protoJSON) == 0 || string(protoJSON) == "null" {
		protoJSON = []byte("{}")
	}
	attrsJSON, _ := json.Marshal(d.Attrs)
	if len(attrsJSON) == 0 || string(attrsJSON) == "null" {
		attrsJSON = []byte("{}")
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var portLayoutRaw []byte
	if err := tx.QueryRow(ctx, `SELECT port_layout FROM device_profiles WHERE id = $1`, d.ProfileID).Scan(&portLayoutRaw); err != nil {
		return fmt.Errorf("invalid profile_id: %w", err)
	}
	var portGroups []domain.PortGroupSpec
	_ = json.Unmarshal(portLayoutRaw, &portGroups)

	err = tx.QueryRow(ctx, `
		INSERT INTO devices (room_id, rack_id, u_position, mount_face, room_pos_x, room_pos_y, profile_id, name, asset_tag, serial_number, mgmt_ip, protocol_cfg, status, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id, version, updated_at`,
		d.RoomID, d.RackID, d.UPosition, d.MountFace, d.RoomPosX, d.RoomPosY, d.ProfileID,
		strings.TrimSpace(d.Name), strings.TrimSpace(d.AssetTag), strings.TrimSpace(d.SerialNumber),
		strings.TrimSpace(d.MgmtIP), protoJSON, d.Status, attrsJSON).Scan(&d.ID, &d.Version, &d.UpdatedAt)
	if err != nil {
		return err
	}

	ifBatch := &pgx.Batch{}
	ifIdx := 1
	totalPorts := 0
	for _, pg := range portGroups {
		for n := 0; n < pg.Count; n++ {
			portName := fmt.Sprintf("%s%d", pg.Prefix, pg.Start+n)
			ifBatch.Queue(`
				INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, description, peer_label)
				VALUES ($1,$2,$3,$4,$5,'up','up','','预留')
				ON CONFLICT (device_id, name) DO NOTHING`,
				d.ID, portName, ifIdx, pg.PortCategory, pg.SpeedMbps)
			ifIdx++
			totalPorts++
		}
	}
	if totalPorts > 0 {
		br := tx.SendBatch(ctx, ifBatch)
		for i := 0; i < totalPorts; i++ {
			if _, execErr := br.Exec(); execErr != nil {
				_ = br.Close()
				return execErr
			}
		}
		_ = br.Close()
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "create", "device", d.ID, map[string]any{"name": d.Name, "profile_id": d.ProfileID, "room_id": d.RoomID})
	return nil
}

func (s *PGStore) DeleteDevice(ctx context.Context, id, actor string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("device not found")
	}
	s.recordAudit(ctx, actor, "delete", "device", id, map[string]any{"deleted": true})
	return nil
}

// --- Power Feed Upsert ---

func (s *PGStore) UpsertPowerFeed(ctx context.Context, pf *domain.PowerFeed, updateUPS, updatePDU, updateBreaker bool) error {
	if pf.FeedSlot != "A" && pf.FeedSlot != "B" {
		return fmt.Errorf("feed_slot must be A or B")
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO power_feeds (device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (device_id, feed_slot) DO UPDATE SET
			upstream_ups_id = CASE WHEN $6 THEN EXCLUDED.upstream_ups_id ELSE power_feeds.upstream_ups_id END,
			upstream_pdu_id = CASE WHEN $7 THEN EXCLUDED.upstream_pdu_id ELSE power_feeds.upstream_pdu_id END,
			circuit_breaker = CASE WHEN $8 THEN EXCLUDED.circuit_breaker ELSE power_feeds.circuit_breaker END
		RETURNING id, upstream_ups_id, upstream_pdu_id, circuit_breaker`,
		pf.DeviceID, pf.FeedSlot, pf.UpstreamUPSID, pf.UpstreamPDUID, pf.CircuitBreaker, updateUPS, updatePDU, updateBreaker).
		Scan(&pf.ID, &pf.UpstreamUPSID, &pf.UpstreamPDUID, &pf.CircuitBreaker)
}

// --- Users, Password & Audit Logs ---

func (s *PGStore) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	if len(newPassword) < 8 {
		return fmt.Errorf("新密码长度不能少于 8 位")
	}
	var currentHash string
	if err := s.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&currentHash); err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(oldPassword)); err != nil {
		return fmt.Errorf("当前密码不正确")
	}
	nextHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE users SET password_hash = $2, token_valid_after = NOW() WHERE id = $1`, userID, string(nextHash))
	return err
}

// RevokeUserTokens advances token_valid_after to NOW() so all prior JWT sessions for this user become invalid.
func (s *PGStore) RevokeUserTokens(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" || strings.HasPrefix(userID, "api_token:") || userID == "demo-admin" {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `UPDATE users SET token_valid_after = GREATEST(token_valid_after,NOW(),$2) WHERE id = $1`, userID, time.Now().UTC())
	return err
}

// GetUserTokenState returns whether a user account is active and the timestamp before which JWTs are revoked.
func (s *PGStore) GetUserTokenState(ctx context.Context, userID string) (bool, time.Time, error) {
	var isActive bool
	var validAfter time.Time
	err := s.Pool.QueryRow(ctx, `SELECT is_active, token_valid_after FROM users WHERE id = $1`, userID).Scan(&isActive, &validAfter)
	return isActive, validAfter, err
}

func (s *PGStore) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id, u.username, u.display_name, u.role, u.vendor_id, u.notify_phone, u.is_active, u.created_at,
		       COALESCE(array_agg(uls.location_id::text ORDER BY uls.location_id) FILTER (WHERE uls.location_id IS NOT NULL), '{}')
		FROM users u
		LEFT JOIN user_location_scopes uls ON uls.user_id = u.id
		GROUP BY u.id
		ORDER BY u.created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.VendorID, &u.NotifyPhone, &u.IsActive, &u.CreatedAt, &u.SiteScopes); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// EnsureBootstrapAdmin creates an initial admin user ONLY when the users table is completely empty.
// Safe for production nodemo deployments: never overwrites or resets existing accounts.
func (s *PGStore) EnsureBootstrapAdmin(ctx context.Context, username, password string) (bool, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		username = "admin"
	}
	if strings.TrimSpace(password) == "" {
		return false, nil
	}
	if len(password) < 10 {
		return false, fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD 长度不能少于 10 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7042010)`); err != nil {
		return false, err
	}
	var cnt int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&cnt); err != nil {
		return false, err
	}
	if cnt > 0 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO users(username,password_hash,display_name,role,is_active) VALUES($1,$2,'系统管理员','admin',true)`, username, string(hash)); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(actor,action,entity_type,entity_id,diff) VALUES('bootstrap','create','user',$1,'{}'::jsonb)`, username); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (s *PGStore) CreateUser(ctx context.Context, actor, username, password, displayName, role string, vendorID *string, siteScopes []string, notifyPhone string) (*domain.User, error) {
	username = strings.TrimSpace(username)
	if username == "" || len(password) < 8 {
		return nil, fmt.Errorf("用户名不能为空且密码不少于 8 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u domain.User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, display_name, role, vendor_id, notify_phone, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,true)
		RETURNING id, username, display_name, role, vendor_id, notify_phone, is_active, created_at`,
		username, string(hash), displayName, role, vendorID, notifyPhone).Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.VendorID, &u.NotifyPhone, &u.IsActive, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	for _, locID := range siteScopes {
		if strings.TrimSpace(locID) != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO user_location_scopes (user_id, location_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, u.ID, locID); err != nil {
				return nil, err
			}
		}
	}
	u.SiteScopes = siteScopes
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "create", "user", u.ID, map[string]any{"username": u.Username, "role": u.Role})
	return &u, nil
}

func (s *PGStore) UpdateUserAdmin(ctx context.Context, actor, userID string, displayName, role *string, vendorID **string, siteScopes *[]string, isActive *bool, newPassword *string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if newPassword != nil && *newPassword != "" {
		if len(*newPassword) < 8 {
			return fmt.Errorf("重置密码不少于 8 位")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*newPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, string(hash)); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users
		SET display_name = COALESCE($2, display_name),
		    role = COALESCE($3, role),
		    is_active = COALESCE($4, is_active)
		WHERE id = $1`, userID, displayName, role, isActive); err != nil {
		return err
	}
	if vendorID != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET vendor_id = $2 WHERE id = $1`, userID, *vendorID); err != nil {
			return err
		}
	}
	if siteScopes != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM user_location_scopes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, locID := range *siteScopes {
			if strings.TrimSpace(locID) != "" {
				if _, err := tx.Exec(ctx, `INSERT INTO user_location_scopes (user_id, location_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, locID); err != nil {
					return err
				}
			}
		}
	}
	if (newPassword != nil && *newPassword != "") || role != nil || isActive != nil || vendorID != nil || siteScopes != nil {
		if _, err := tx.Exec(ctx, `UPDATE users SET token_valid_after = NOW() WHERE id = $1`, userID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "update", "user", userID, map[string]any{"role": role, "is_active": isActive})
	return nil
}

// GetUsernameByID resolves a user's username by UUID for lockout reset and auditing.
func (s *PGStore) GetUsernameByID(ctx context.Context, userID string) (string, error) {
	var username string
	err := s.Pool.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, userID).Scan(&username)
	return username, err
}

// RevokeUserSessionsAdmin immediately invalidates all active JWT sessions for a user and records an audit event.
func (s *PGStore) RevokeUserSessionsAdmin(ctx context.Context, actor, userID string) (string, error) {
	var username string
	err := s.Pool.QueryRow(ctx, `UPDATE users SET token_valid_after = NOW() WHERE id = $1 RETURNING username`, userID).Scan(&username)
	if err != nil {
		return "", err
	}
	s.recordAudit(ctx, actor, "revoke_sessions", "user", userID, map[string]any{"username": username})
	return username, nil
}

type AuditLogFilter struct {
	Actor  string
	Action string
	Query  string
	Limit  int
}

func (s *PGStore) ListAuditLogs(ctx context.Context, limit int) ([]domain.AuditLogItem, error) {
	return s.ListAuditLogsFiltered(ctx, AuditLogFilter{Limit: limit})
}

func (s *PGStore) ListAuditLogsFiltered(ctx context.Context, f AuditLogFilter) ([]domain.AuditLogItem, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	conds := []string{"1=1"}
	args := make([]any, 0, 4)
	argIdx := 1
	if actor := strings.TrimSpace(f.Actor); actor != "" {
		conds = append(conds, fmt.Sprintf("LOWER(actor) LIKE $%d", argIdx))
		args = append(args, "%"+strings.ToLower(actor)+"%")
		argIdx++
	}
	if action := strings.TrimSpace(f.Action); action != "" {
		conds = append(conds, fmt.Sprintf("LOWER(action) = $%d", argIdx))
		args = append(args, strings.ToLower(action))
		argIdx++
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		conds = append(conds, fmt.Sprintf("(LOWER(actor) LIKE $%d OR LOWER(action) LIKE $%d OR LOWER(entity_type) LIKE $%d OR LOWER(COALESCE(entity_id::text,'')) LIKE $%d OR LOWER(COALESCE(diff::text,'')) LIKE $%d)", argIdx, argIdx, argIdx, argIdx, argIdx))
		args = append(args, like)
		argIdx++
	}
	args = append(args, limit)
	sqlText := fmt.Sprintf(`
		SELECT id, occurred_at, actor, action, entity_type, entity_id, diff
		FROM audit_logs
		WHERE %s
		ORDER BY occurred_at DESC
		LIMIT $%d`, strings.Join(conds, " AND "), argIdx)
	rows, err := s.Pool.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AuditLogItem, 0)
	for rows.Next() {
		var item domain.AuditLogItem
		var diffRaw []byte
		if err := rows.Scan(&item.ID, &item.OccurredAt, &item.Actor, &item.Action, &item.EntityType, &item.EntityID, &diffRaw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(diffRaw, &item.Diff)
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListStackMembers returns all devices belonging to a switch stack_group ordered by stack_member_id, with interfaces loaded.
func (s *PGStore) ListStackMembers(ctx context.Context, stackGroup string) ([]domain.Device, error) {
	if strings.TrimSpace(stackGroup) == "" {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y,
		       d.profile_id, p.slug, p.category, p.vendor, p.model, p.u_size, p.rated_power_w, p.front_image_url,
		       d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.protocol_cfg, d.status, d.version, d.attrs, d.updated_at
		FROM devices d
		JOIN device_profiles p ON p.id = d.profile_id
		WHERE d.attrs->>'stack_group' = $1
		ORDER BY COALESCE(NULLIF(regexp_replace(COALESCE(d.attrs->>'stack_member_id', ''), '[^0-9]', '', 'g'), ''), '99')::int ASC, d.name ASC`,
		stackGroup)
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
		MaskSecrets(d.ProtocolCfg)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for idx := range out {
		ifaces, err := s.ListInterfaces(ctx, out[idx].ID)
		if err == nil {
			out[idx].Interfaces = ifaces
		}
	}
	return out, nil
}

// ListRoomPowerFeeds returns electrical routing feeds (device <- PDU/UPS/breaker) for a room.
func (s *PGStore) ListRoomPowerFeeds(ctx context.Context, roomID string) ([]domain.PowerFeed, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT pf.id, pf.device_id::text, d.name, pf.feed_slot,
		       pf.upstream_ups_id::text, COALESCE(u.name,''),
		       pf.upstream_pdu_id::text, COALESCE(pf.circuit_breaker,'')
		FROM power_feeds pf
		JOIN devices d ON d.id = pf.device_id
		LEFT JOIN devices u ON u.id = pf.upstream_ups_id
		WHERE d.room_id = $1
		ORDER BY d.name, pf.feed_slot`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.PowerFeed, 0)
	for rows.Next() {
		var pf domain.PowerFeed
		if err := rows.Scan(&pf.ID, &pf.DeviceID, &pf.DeviceName, &pf.FeedSlot, &pf.UpstreamUPSID, &pf.UpstreamUPS, &pf.UpstreamPDUID, &pf.CircuitBreaker); err != nil {
			return nil, err
		}
		out = append(out, pf)
	}
	return out, rows.Err()
}

// GetRackRoomID returns the parent room UUID for a rack.
func (s *PGStore) GetRackRoomID(ctx context.Context, rackID string) (string, error) {
	var roomID string
	err := s.Pool.QueryRow(ctx, `SELECT room_id::text FROM racks WHERE id = $1`, rackID).Scan(&roomID)
	return roomID, err
}

// GetDeviceRoomID returns the parent room UUID for a device.
func (s *PGStore) GetDeviceRoomID(ctx context.Context, deviceID string) (string, error) {
	var roomID string
	err := s.Pool.QueryRow(ctx, `SELECT room_id::text FROM devices WHERE id = $1`, deviceID).Scan(&roomID)
	return roomID, err
}

// VendorRoomIDs returns room UUIDs where a vendor currently owns at least one rectification order.
func (s *PGStore) VendorRoomIDs(ctx context.Context, vendorID string) (map[string]bool, error) {
	out := make(map[string]bool)
	if vendorID == "" {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT location_id::text FROM rectifications
		WHERE vendor_id = $1 AND location_id IS NOT NULL`, vendorID)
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

// ParsePatchPortsCSV parses ODF/patch-panel port mapping CSV lines:
// device_name, port_name, face(front|rear), peer_port_label, cable_label
func ParsePatchPortsCSV(raw string) ([]domain.PatchPort, []string) {
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	var out []domain.PatchPort
	var warnings []string
	lineNo := 0
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		lineNo++
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("第 %d 行 CSV 解析失败: %v", lineNo, err))
			continue
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		first := strings.TrimSpace(rec[0])
		if strings.HasPrefix(first, "#") {
			continue
		}
		if lineNo == 1 && (strings.EqualFold(first, "device_name") || first == "设备名称" || first == "配线架") {
			continue
		}
		if len(rec) < 4 {
			warnings = append(warnings, fmt.Sprintf("第 %d 行字段不足（需 device_name,port_name,face,peer_port_label[,cable_label]）", lineNo))
			continue
		}
		devName := strings.TrimSpace(rec[0])
		portName := strings.TrimSpace(rec[1])
		faceRaw := strings.ToLower(strings.TrimSpace(rec[2]))
		peerLabel := strings.TrimSpace(rec[3])
		cableLabel := ""
		if len(rec) >= 5 {
			cableLabel = strings.TrimSpace(rec[4])
		}
		face := faceRaw
		switch faceRaw {
		case "front", "前", "前面板":
			face = "front"
		case "rear", "后", "后面板":
			face = "rear"
		}
		if face != "front" && face != "rear" {
			warnings = append(warnings, fmt.Sprintf("第 %d 行 face=%q 无效（仅支持 front/rear）", lineNo, rec[2]))
			continue
		}
		if devName == "" || portName == "" {
			warnings = append(warnings, fmt.Sprintf("第 %d 行设备名或端口名为空", lineNo))
			continue
		}
		out = append(out, domain.PatchPort{
			DeviceName:    devName,
			PortName:      portName,
			Face:          face,
			PeerPortLabel: peerLabel,
			CableLabel:    cableLabel,
		})
	}
	return out, warnings
}

// ImportPatchPortsCSV resolves device names and upserts patch_ports rows in batch.
func (s *PGStore) ImportPatchPortsCSV(ctx context.Context, raw string, scope *domain.ScopeFilter) (int, []string, error) {
	rowsParsed, warnings := ParsePatchPortsCSV(raw)
	if len(rowsParsed) == 0 {
		return 0, warnings, nil
	}
	dRows, err := s.Pool.Query(ctx, `SELECT id::text, name, room_id::text FROM devices`)
	if err != nil {
		return 0, warnings, err
	}
	type devLoc struct {
		id     string
		roomID string
	}
	devByName := make(map[string]devLoc)
	for dRows.Next() {
		var id, name, roomID string
		if dRows.Scan(&id, &name, &roomID) == nil {
			devByName[strings.ToLower(strings.TrimSpace(name))] = devLoc{id: id, roomID: roomID}
		}
	}
	dRows.Close()

	// Pre-validate scope so restricted callers cannot partially import unauthorized rooms
	if scope != nil && scope.Restricted {
		for _, item := range rowsParsed {
			if dev, ok := devByName[strings.ToLower(item.DeviceName)]; ok {
				if !scope.AllowsLocation(dev.roomID) {
					return 0, warnings, fmt.Errorf("%w: 无权导入非管辖机房设备 %q 的配线端口", ErrScopeForbidden, item.DeviceName)
				}
			}
		}
	}

	applied := 0
	for _, item := range rowsParsed {
		dev, ok := devByName[strings.ToLower(item.DeviceName)]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("未找到设备 %q，已跳过端口 %s", item.DeviceName, item.PortName))
			continue
		}
		if _, err := s.Pool.Exec(ctx, `
			INSERT INTO patch_ports (device_id, port_name, face, peer_port_label, cable_label)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (device_id, face, port_name) DO UPDATE SET
				peer_port_label = EXCLUDED.peer_port_label,
				cable_label = EXCLUDED.cable_label`,
			dev.id, item.PortName, item.Face, item.PeerPortLabel, item.CableLabel); err != nil {
			warnings = append(warnings, fmt.Sprintf("写入 %s/%s 失败: %v", item.DeviceName, item.PortName, err))
			continue
		}
		applied++
	}
	return applied, warnings, nil
}

func (s *PGStore) RevokeUserTokensAfter(ctx context.Context, userID string, issuedAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET token_valid_after=GREATEST(token_valid_after,NOW(),$2) WHERE id=$1`, userID, issuedAt.Add(time.Millisecond))
	return err
}

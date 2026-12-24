package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ProfileUConflict struct {
	RackID         string `json:"rack_id"`
	RackCode       string `json:"rack_code"`
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name"`
	UPosition      int    `json:"u_position"`
	ConflictWith   string `json:"conflict_with"`
	Reason         string `json:"reason"`
	RequestedUSize int    `json:"requested_u_size"`
	RackUHeight    int    `json:"rack_u_height"`
}

type ProfileConflictError struct {
	Message   string             `json:"error"`
	Conflicts []ProfileUConflict `json:"conflicts"`
}

func (e *ProfileConflictError) Error() string {
	return e.Message
}

type ProfilePortSyncResult struct {
	ProfileID      string `json:"profile_id"`
	DeviceID       string `json:"device_id,omitempty"`
	DevicesChecked int    `json:"devices_checked"`
	DevicesUpdated int    `json:"devices_updated"`
	PortsAdded     int    `json:"ports_added"`
}

func scanDeviceProfileRow(row pgx.Row) (domain.DeviceProfile, error) {
	var p domain.DeviceProfile
	var specsRaw, portsRaw, tplRaw, schemaRaw []byte
	var eosDate, eolDate *time.Time
	var updatedAt *time.Time
	err := row.Scan(
		&p.ID, &p.Slug, &p.Category, &p.Vendor, &p.Model,
		&p.USize, &p.FormFactor, &p.IsFullDepth, &p.RatedPowerW,
		&p.WeightKG, &p.Airflow, &p.PowerInputs, &eosDate, &eolDate,
		&specsRaw, &p.FrontImageURL, &p.RearImageURL, &portsRaw, &tplRaw, &schemaRaw,
		&p.Source, &p.IsCustomized, &p.IsArchived, &updatedAt,
		&p.DeviceCount, &p.IncidentCount,
	)
	if err != nil {
		return domain.DeviceProfile{}, err
	}
	if eosDate != nil {
		s := eosDate.Format("2006-01-02")
		p.EOSDate = &s
	}
	if eolDate != nil {
		s := eolDate.Format("2006-01-02")
		p.EOLDate = &s
	}
	p.UpdatedAt = updatedAt
	_ = json.Unmarshal(specsRaw, &p.Specs)
	_ = json.Unmarshal(portsRaw, &p.PortLayout)
	_ = json.Unmarshal(tplRaw, &p.CollectTemplate)
	_ = json.Unmarshal(schemaRaw, &p.CustomSchema)
	if p.Specs == nil {
		p.Specs = domain.JSONMap{}
	}
	if p.PortLayout == nil {
		p.PortLayout = []domain.PortGroupSpec{}
	}
	if p.CollectTemplate == nil {
		p.CollectTemplate = domain.JSONMap{}
	}
	if p.CustomSchema == nil {
		p.CustomSchema = domain.JSONMap{}
	}
	return p, nil
}

const profileSelectSQL = `
	SELECT p.id, p.slug, p.category, p.vendor, p.model,
	       p.u_size, COALESCE(p.form_factor, 'rack'), p.is_full_depth, p.rated_power_w,
	       COALESCE(p.weight_kg, 0)::float8, COALESCE(p.airflow, 'front_to_rear'),
	       COALESCE(p.power_inputs, 1), p.eos_date, p.eol_date,
	       p.specs, COALESCE(p.front_image_url, ''), COALESCE(p.rear_image_url, ''),
	       p.port_layout, p.collect_template, p.custom_schema,
	       COALESCE(p.source, 'builtin'), COALESCE(p.is_customized, FALSE),
	       COALESCE(p.is_archived, FALSE), p.updated_at,
	       COALESCE(dc.cnt, 0)::int AS device_count,
	       COALESCE(ic.cnt, 0)::int AS incident_count
	FROM device_profiles p
	LEFT JOIN (SELECT profile_id, count(*) AS cnt FROM devices GROUP BY profile_id) dc ON dc.profile_id = p.id
	LEFT JOIN (SELECT profile_id, count(*) AS cnt FROM incidents WHERE profile_id IS NOT NULL GROUP BY profile_id) ic ON ic.profile_id = p.id`

func (s *PGStore) GetProfileByID(ctx context.Context, id string) (domain.DeviceProfile, error) {
	return scanDeviceProfileRow(s.Pool.QueryRow(ctx, profileSelectSQL+` WHERE p.id = $1`, id))
}

func (s *PGStore) GetProfileBySlug(ctx context.Context, slug string) (domain.DeviceProfile, error) {
	return scanDeviceProfileRow(s.Pool.QueryRow(ctx, profileSelectSQL+` WHERE p.slug = $1`, slug))
}

func marshalProfileJSONFields(p domain.DeviceProfile) ([]byte, []byte, []byte, []byte) {
	specsJSON, _ := json.Marshal(p.Specs)
	if len(specsJSON) == 0 || string(specsJSON) == "null" {
		specsJSON = []byte("{}")
	}
	portsJSON, _ := json.Marshal(p.PortLayout)
	if len(portsJSON) == 0 || string(portsJSON) == "null" {
		portsJSON = []byte("[]")
	}
	tplJSON, _ := json.Marshal(p.CollectTemplate)
	if len(tplJSON) == 0 || string(tplJSON) == "null" {
		tplJSON = []byte("{}")
	}
	schemaJSON, _ := json.Marshal(p.CustomSchema)
	if len(schemaJSON) == 0 || string(schemaJSON) == "null" {
		schemaJSON = []byte("{}")
	}
	return specsJSON, portsJSON, tplJSON, schemaJSON
}

func nullableDateArg(v *string) any {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil
	}
	return strings.TrimSpace(*v)
}

func (s *PGStore) CreateProfile(ctx context.Context, actor string, p *domain.DeviceProfile) error {
	if p.Source == "" {
		p.Source = "custom"
	}
	if err := profile.ValidateAndNormalize(p); err != nil {
		return err
	}
	specsJSON, portsJSON, tplJSON, schemaJSON := marshalProfileJSONFields(*p)

	err := s.Pool.QueryRow(ctx, `
		INSERT INTO device_profiles (
			slug, category, vendor, model, u_size, form_factor, is_full_depth, rated_power_w,
			weight_kg, airflow, power_inputs, eos_date, eol_date,
			specs, front_image_url, rear_image_url, port_layout, collect_template, custom_schema,
			source, is_customized, is_archived, updated_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,FALSE,FALSE,now())
		RETURNING id, updated_at`,
		p.Slug, p.Category, p.Vendor, p.Model, p.USize, p.FormFactor, p.IsFullDepth, p.RatedPowerW,
		p.WeightKG, p.Airflow, p.PowerInputs, nullableDateArg(p.EOSDate), nullableDateArg(p.EOLDate),
		specsJSON, p.FrontImageURL, p.RearImageURL, portsJSON, tplJSON, schemaJSON, p.Source,
	).Scan(&p.ID, &p.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("型号标识 (slug: %s) 已存在，请修改型号名称或 slug", p.Slug)
		}
		return err
	}
	s.recordAudit(ctx, actor, "create", "device_profile", p.ID, map[string]any{
		"slug": p.Slug, "vendor": p.Vendor, "model": p.Model, "category": p.Category, "source": p.Source,
	})
	return nil
}

// checkProfileRackConflicts validates that changing a profile's u_size or is_full_depth
// will not overflow any rack height or collide with any other device in the same rack.
func checkProfileRackConflicts(ctx context.Context, tx pgx.Tx, profileID string, newUSize float64, newFullDepth bool) ([]ProfileUConflict, error) {
	newSpan := int(math.Ceil(newUSize))
	if newSpan < 1 {
		newSpan = 1
	}

	type rackedTarget struct {
		devID     string
		devName   string
		rackID    string
		rackCode  string
		rackU     int
		uPos      int
		mountFace string
	}
	rows, err := tx.Query(ctx, `
		SELECT d.id::text, d.name, d.rack_id::text, r.code, r.u_height, d.u_position, COALESCE(d.mount_face, 'front')
		FROM devices d
		JOIN racks r ON r.id = d.rack_id
		WHERE d.profile_id = $1
		  AND d.rack_id IS NOT NULL
		  AND d.u_position IS NOT NULL
		  AND COALESCE(d.mount_face, 'front') NOT IN ('side', 'room')
		ORDER BY r.code, d.u_position`, profileID)
	if err != nil {
		return nil, err
	}
	var targets []rackedTarget
	rackIDs := make(map[string]bool)
	for rows.Next() {
		var t rackedTarget
		if err := rows.Scan(&t.devID, &t.devName, &t.rackID, &t.rackCode, &t.rackU, &t.uPos, &t.mountFace); err != nil {
			rows.Close()
			return nil, err
		}
		targets = append(targets, t)
		rackIDs[t.rackID] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, nil
	}

	type peerDev struct {
		devID     string
		devName   string
		profileID string
		uPos      int
		uSpan     int
		fullDepth bool
		mountFace string
	}
	peersByRack := make(map[string][]peerDev, len(rackIDs))
	for rid := range rackIDs {
		pRows, err := tx.Query(ctx, `
			SELECT d.id::text, d.name, d.profile_id::text, d.u_position, p.u_size, p.is_full_depth, COALESCE(d.mount_face, 'front')
			FROM devices d
			JOIN device_profiles p ON p.id = d.profile_id
			WHERE d.rack_id = $1
			  AND d.u_position IS NOT NULL
			  AND COALESCE(d.mount_face, 'front') NOT IN ('side', 'room')`, rid)
		if err != nil {
			return nil, err
		}
		for pRows.Next() {
			var pd peerDev
			var uSize float64
			if err := pRows.Scan(&pd.devID, &pd.devName, &pd.profileID, &pd.uPos, &uSize, &pd.fullDepth, &pd.mountFace); err != nil {
				pRows.Close()
				return nil, err
			}
			if pd.profileID == profileID {
				pd.uSpan = newSpan
				pd.fullDepth = newFullDepth
			} else {
				sp := int(math.Ceil(uSize))
				if sp < 1 {
					sp = 1
				}
				pd.uSpan = sp
			}
			peersByRack[rid] = append(peersByRack[rid], pd)
		}
		pRows.Close()
		if err := pRows.Err(); err != nil {
			return nil, err
		}
	}

	var conflicts []ProfileUConflict
	for _, t := range targets {
		topU := t.uPos + newSpan - 1
		if topU > t.rackU {
			conflicts = append(conflicts, ProfileUConflict{
				RackID:         t.rackID,
				RackCode:       t.rackCode,
				DeviceID:       t.devID,
				DeviceName:     t.devName,
				UPosition:      t.uPos,
				ConflictWith:   fmt.Sprintf("机柜顶部 (%dU)", t.rackU),
				Reason:         fmt.Sprintf("调整为 %dU 后顶部将达到 %dU，超出机柜总高度 %dU", newSpan, topU, t.rackU),
				RequestedUSize: newSpan,
				RackUHeight:    t.rackU,
			})
			continue
		}
		for _, peer := range peersByRack[t.rackID] {
			if peer.devID == t.devID {
				continue
			}
			peerTop := peer.uPos + peer.uSpan - 1
			if topU < peer.uPos || t.uPos > peerTop {
				continue
			}
			// Check front/rear depth collision
			facesOverlap := newFullDepth || peer.fullDepth || strings.EqualFold(t.mountFace, peer.mountFace)
			if !facesOverlap {
				continue
			}
			conflicts = append(conflicts, ProfileUConflict{
				RackID:         t.rackID,
				RackCode:       t.rackCode,
				DeviceID:       t.devID,
				DeviceName:     t.devName,
				UPosition:      t.uPos,
				ConflictWith:   fmt.Sprintf("%s (%dU-%dU)", peer.devName, peer.uPos, peerTop),
				Reason:         fmt.Sprintf("调整后占用 %dU-%dU，与同机柜设备 %s 槽位冲突", t.uPos, topU, peer.devName),
				RequestedUSize: newSpan,
				RackUHeight:    t.rackU,
			})
			break
		}
	}
	return conflicts, nil
}

func (s *PGStore) UpdateProfile(ctx context.Context, id, actor string, next *domain.DeviceProfile) (domain.DeviceProfile, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.DeviceProfile{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curSlug, curSource string
	var curUSize float64
	var curFullDepth, curCustomized bool
	err = tx.QueryRow(ctx, `
		SELECT slug, source, u_size, is_full_depth, is_customized
		FROM device_profiles WHERE id = $1 FOR UPDATE`, id).Scan(
		&curSlug, &curSource, &curUSize, &curFullDepth, &curCustomized,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DeviceProfile{}, fmt.Errorf("device profile not found")
		}
		return domain.DeviceProfile{}, err
	}

	// Preserve existing slug if caller didn't send one; builtin slugs stay immutable so SyncProfiles & reset always match.
	if curSource == "builtin" || strings.TrimSpace(next.Slug) == "" {
		next.Slug = curSlug
	}
	next.Source = curSource
	if err := profile.ValidateAndNormalize(next); err != nil {
		return domain.DeviceProfile{}, err
	}

	// Guard structural rack collisions if u_size increased or full-depth tightened
	if next.USize != curUSize || next.IsFullDepth != curFullDepth {
		conflicts, err := checkProfileRackConflicts(ctx, tx, id, next.USize, next.IsFullDepth)
		if err != nil {
			return domain.DeviceProfile{}, err
		}
		if len(conflicts) > 0 {
			return domain.DeviceProfile{}, &ProfileConflictError{
				Message:   fmt.Sprintf("无法修改 U 高或安装深度：将与全网 %d 台已上架设备发生机柜 U 位冲突", len(conflicts)),
				Conflicts: conflicts,
			}
		}
	}

	nextCustomized := curCustomized
	if curSource == "builtin" {
		nextCustomized = true
	}
	specsJSON, portsJSON, tplJSON, schemaJSON := marshalProfileJSONFields(*next)

	_, err = tx.Exec(ctx, `
		UPDATE device_profiles
		SET slug = $2,
		    category = $3,
		    vendor = $4,
		    model = $5,
		    u_size = $6,
		    form_factor = $7,
		    is_full_depth = $8,
		    rated_power_w = $9,
		    weight_kg = $10,
		    airflow = $11,
		    power_inputs = $12,
		    eos_date = $13,
		    eol_date = $14,
		    specs = $15,
		    front_image_url = $16,
		    rear_image_url = $17,
		    port_layout = $18,
		    collect_template = $19,
		    custom_schema = $20,
		    is_customized = $21,
		    updated_at = now()
		WHERE id = $1`,
		id, next.Slug, next.Category, next.Vendor, next.Model, next.USize, next.FormFactor, next.IsFullDepth, next.RatedPowerW,
		next.WeightKG, next.Airflow, next.PowerInputs, nullableDateArg(next.EOSDate), nullableDateArg(next.EOLDate),
		specsJSON, next.FrontImageURL, next.RearImageURL, portsJSON, tplJSON, schemaJSON, nextCustomized,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.DeviceProfile{}, fmt.Errorf("型号标识 (slug: %s) 已被其他型号占用", next.Slug)
		}
		return domain.DeviceProfile{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.DeviceProfile{}, err
	}
	s.recordAudit(ctx, actor, "update", "device_profile", id, map[string]any{
		"slug": next.Slug, "vendor": next.Vendor, "model": next.Model, "u_size": next.USize, "is_customized": nextCustomized,
	})
	return s.GetProfileByID(ctx, id)
}

func (s *PGStore) UpsertImportedProfile(ctx context.Context, actor string, p *domain.DeviceProfile) (domain.DeviceProfile, bool, error) {
	if p.Source == "" {
		p.Source = "netbox"
	}
	if err := profile.ValidateAndNormalize(p); err != nil {
		return domain.DeviceProfile{}, false, err
	}
	existing, err := s.GetProfileBySlug(ctx, p.Slug)
	if err == nil {
		updated, uErr := s.UpdateProfile(ctx, existing.ID, actor, p)
		return updated, false, uErr
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.DeviceProfile{}, false, err
	}
	if err := s.CreateProfile(ctx, actor, p); err != nil {
		return domain.DeviceProfile{}, false, err
	}
	created, err := s.GetProfileByID(ctx, p.ID)
	return created, true, err
}

func (s *PGStore) CloneProfile(ctx context.Context, sourceID, actor, newSlug, newVendor, newModel string) (domain.DeviceProfile, error) {
	src, err := s.GetProfileByID(ctx, sourceID)
	if err != nil {
		return domain.DeviceProfile{}, fmt.Errorf("源设备型号不存在")
	}
	clone := src
	clone.ID = ""
	clone.Source = "custom"
	clone.IsCustomized = false
	clone.IsArchived = false
	clone.DeviceCount = 0
	clone.IncidentCount = 0
	if strings.TrimSpace(newVendor) != "" {
		clone.Vendor = strings.TrimSpace(newVendor)
	}
	if strings.TrimSpace(newModel) != "" {
		clone.Model = strings.TrimSpace(newModel)
	} else {
		clone.Model = src.Model + " (Custom)"
	}
	if strings.TrimSpace(newSlug) != "" {
		clone.Slug = profile.NormalizeSlug(newSlug)
	} else {
		base := profile.BuildSlug(clone.Vendor, clone.Model)
		if base == src.Slug {
			base = src.Slug + "-custom"
		}
		clone.Slug = s.ensureUniqueProfileSlug(ctx, base)
	}
	if err := s.CreateProfile(ctx, actor, &clone); err != nil {
		return domain.DeviceProfile{}, err
	}
	return s.GetProfileByID(ctx, clone.ID)
}

func (s *PGStore) ensureUniqueProfileSlug(ctx context.Context, base string) string {
	cand := base
	for i := 2; i <= 50; i++ {
		var exists bool
		_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM device_profiles WHERE slug = $1)`, cand).Scan(&exists)
		if !exists {
			return cand
		}
		cand = fmt.Sprintf("%s-%d", base, i)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix()%10000)
}

func (s *PGStore) ResetBuiltinProfile(ctx context.Context, id, actor string, builtinDef domain.DeviceProfile) (domain.DeviceProfile, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.DeviceProfile{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curSource string
	var curUSize float64
	var curFullDepth bool
	err = tx.QueryRow(ctx, `SELECT source, u_size, is_full_depth FROM device_profiles WHERE id = $1 FOR UPDATE`, id).Scan(
		&curSource, &curUSize, &curFullDepth,
	)
	if err != nil {
		return domain.DeviceProfile{}, fmt.Errorf("device profile not found")
	}
	if curSource != "builtin" {
		return domain.DeviceProfile{}, fmt.Errorf("仅内置标准型号支持恢复默认")
	}

	if err := profile.ValidateAndNormalize(&builtinDef); err != nil {
		return domain.DeviceProfile{}, err
	}
	if builtinDef.USize != curUSize || builtinDef.IsFullDepth != curFullDepth {
		conflicts, err := checkProfileRackConflicts(ctx, tx, id, builtinDef.USize, builtinDef.IsFullDepth)
		if err != nil {
			return domain.DeviceProfile{}, err
		}
		if len(conflicts) > 0 {
			return domain.DeviceProfile{}, &ProfileConflictError{
				Message:   fmt.Sprintf("无法恢复默认 U 高：将与全网 %d 台已上架设备发生机柜 U 位冲突", len(conflicts)),
				Conflicts: conflicts,
			}
		}
	}

	specsJSON, portsJSON, tplJSON, schemaJSON := marshalProfileJSONFields(builtinDef)
	_, err = tx.Exec(ctx, `
		UPDATE device_profiles
		SET category = $2,
		    vendor = $3,
		    model = $4,
		    u_size = $5,
		    form_factor = $6,
		    is_full_depth = $7,
		    rated_power_w = $8,
		    weight_kg = $9,
		    airflow = $10,
		    power_inputs = $11,
		    eos_date = $12,
		    eol_date = $13,
		    specs = $14,
		    front_image_url = $15,
		    rear_image_url = $16,
		    port_layout = $17,
		    collect_template = $18,
		    custom_schema = $19,
		    is_customized = FALSE,
		    updated_at = now()
		WHERE id = $1`,
		id, builtinDef.Category, builtinDef.Vendor, builtinDef.Model, builtinDef.USize, builtinDef.FormFactor, builtinDef.IsFullDepth, builtinDef.RatedPowerW,
		builtinDef.WeightKG, builtinDef.Airflow, builtinDef.PowerInputs, nullableDateArg(builtinDef.EOSDate), nullableDateArg(builtinDef.EOLDate),
		specsJSON, builtinDef.FrontImageURL, builtinDef.RearImageURL, portsJSON, tplJSON, schemaJSON,
	)
	if err != nil {
		return domain.DeviceProfile{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.DeviceProfile{}, err
	}
	s.recordAudit(ctx, actor, "reset_default", "device_profile", id, map[string]any{"slug": builtinDef.Slug})
	return s.GetProfileByID(ctx, id)
}

func (s *PGStore) SetProfileArchived(ctx context.Context, id, actor string, archived bool) (domain.DeviceProfile, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE device_profiles SET is_archived = $2, updated_at = now() WHERE id = $1`, id, archived)
	if err != nil {
		return domain.DeviceProfile{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.DeviceProfile{}, fmt.Errorf("device profile not found")
	}
	action := "archive"
	if !archived {
		action = "unarchive"
	}
	s.recordAudit(ctx, actor, action, "device_profile", id, map[string]any{"is_archived": archived})
	return s.GetProfileByID(ctx, id)
}

func (s *PGStore) DeleteProfile(ctx context.Context, id, actor string) error {
	p, err := s.GetProfileByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("device profile not found")
		}
		return err
	}
	if p.Source == "builtin" {
		return fmt.Errorf("内置标准型号不可硬删除，请使用「归档」隐藏")
	}
	if p.DeviceCount > 0 {
		return fmt.Errorf("仍有 %d 台在网设备引用该型号，禁止硬删除（请先迁移设备或改用「归档」）", p.DeviceCount)
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM device_profiles WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("device profile not found")
	}
	s.recordAudit(ctx, actor, "delete", "device_profile", id, map[string]any{
		"slug": p.Slug, "vendor": p.Vendor, "model": p.Model,
	})
	return nil
}

// SyncMissingInterfaces additively inserts missing interfaces defined by the profile's port_layout
// without ever modifying or deleting existing ports or cable connections.
func (s *PGStore) SyncMissingInterfaces(ctx context.Context, profileID, deviceID, actor string) (ProfilePortSyncResult, error) {
	res := ProfilePortSyncResult{ProfileID: profileID, DeviceID: deviceID}
	if deviceID != "" && profileID == "" {
		if err := s.Pool.QueryRow(ctx, `SELECT profile_id::text FROM devices WHERE id = $1`, deviceID).Scan(&profileID); err != nil {
			return res, fmt.Errorf("device not found")
		}
		res.ProfileID = profileID
	}

	var portsRaw []byte
	if err := s.Pool.QueryRow(ctx, `SELECT port_layout FROM device_profiles WHERE id = $1`, profileID).Scan(&portsRaw); err != nil {
		return res, fmt.Errorf("device profile not found")
	}
	var portGroups []domain.PortGroupSpec
	_ = json.Unmarshal(portsRaw, &portGroups)

	var targetDeviceIDs []string
	if deviceID != "" {
		targetDeviceIDs = []string{deviceID}
	} else {
		rows, err := s.Pool.Query(ctx, `SELECT id::text FROM devices WHERE profile_id = $1`, profileID)
		if err != nil {
			return res, err
		}
		for rows.Next() {
			var did string
			if err := rows.Scan(&did); err == nil {
				targetDeviceIDs = append(targetDeviceIDs, did)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return res, err
		}
	}

	res.DevicesChecked = len(targetDeviceIDs)
	if len(targetDeviceIDs) == 0 || len(portGroups) == 0 {
		return res, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, did := range targetDeviceIDs {
		var maxIdx int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(if_index), 0) FROM interfaces WHERE device_id = $1`, did).Scan(&maxIdx)
		nextIdx := maxIdx + 1
		addedForDev := 0

		for _, pg := range portGroups {
			for n := 0; n < pg.Count; n++ {
				portName := fmt.Sprintf("%s%d", pg.Prefix, pg.Start+n)
				tag, execErr := tx.Exec(ctx, `
					INSERT INTO interfaces (device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, description, peer_label)
					VALUES ($1,$2,$3,$4,$5,'up','up','','预留')
					ON CONFLICT (device_id, name) DO NOTHING`,
					did, portName, nextIdx, pg.PortCategory, pg.SpeedMbps)
				if execErr != nil {
					return res, execErr
				}
				if tag.RowsAffected() > 0 {
					nextIdx++
					addedForDev++
				}
			}
		}
		if addedForDev > 0 {
			res.DevicesUpdated++
			res.PortsAdded += addedForDev
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	if res.PortsAdded > 0 {
		entityType := "device_profile"
		entityID := profileID
		if deviceID != "" {
			entityType = "device"
			entityID = deviceID
		}
		s.recordAudit(ctx, actor, "sync_ports", entityType, entityID, map[string]any{
			"devices_checked": res.DevicesChecked,
			"devices_updated": res.DevicesUpdated,
			"ports_added":     res.PortsAdded,
		})
	}
	return res, nil
}

type ProfileDeviceUsage struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	RoomID       string  `json:"room_id"`
	RoomCode     string  `json:"room_code"`
	RoomName     string  `json:"room_name"`
	RackID       *string `json:"rack_id,omitempty"`
	RackCode     string  `json:"rack_code,omitempty"`
	UPosition    *int    `json:"u_position,omitempty"`
	MountFace    string  `json:"mount_face"`
	MgmtIP       string  `json:"mgmt_ip"`
	AssetTag     string  `json:"asset_tag"`
	SerialNumber string  `json:"serial_number"`
	Status       string  `json:"status"`
}

func (s *PGStore) ListDevicesByProfile(ctx context.Context, profileID string) ([]ProfileDeviceUsage, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT d.id::text, d.name, d.room_id::text, COALESCE(l.code, ''), COALESCE(l.name, ''),
		       d.rack_id::text, COALESCE(r.code, ''), d.u_position, COALESCE(d.mount_face, 'front'),
		       COALESCE(d.mgmt_ip, ''), COALESCE(d.asset_tag, ''), COALESCE(d.serial_number, ''), COALESCE(d.status, 'online')
		FROM devices d
		LEFT JOIN locations l ON l.id = d.room_id
		LEFT JOIN racks r ON r.id = d.rack_id
		WHERE d.profile_id = $1
		ORDER BY l.code, r.code, d.u_position DESC NULLS LAST, d.name`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ProfileDeviceUsage, 0)
	for rows.Next() {
		var item ProfileDeviceUsage
		if err := rows.Scan(
			&item.ID, &item.Name, &item.RoomID, &item.RoomCode, &item.RoomName,
			&item.RackID, &item.RackCode, &item.UPosition, &item.MountFace,
			&item.MgmtIP, &item.AssetTag, &item.SerialNumber, &item.Status,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}


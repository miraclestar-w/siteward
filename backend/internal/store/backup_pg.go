package store

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type BackupBundle struct {
	SchemaVersion string                     `json:"schema_version"`
	ExportedAt    string                     `json:"exported_at"`
	ExportedBy    string                     `json:"exported_by"`
	SHA256        string                     `json:"sha256"`
	Counts        map[string]int             `json:"counts"`
	Tables        map[string]json.RawMessage `json:"tables"`
}

type BackupRestoreResult struct {
	SchemaVersion string         `json:"schema_version"`
	RestoredAt    string         `json:"restored_at"`
	RestoredBy    string         `json:"restored_by"`
	ImportedRows  map[string]int `json:"imported_rows"`
	TotalApplied  int            `json:"total_applied"`
}

type tableExportSpec struct {
	name string
	sql  string
}

var backupTablesSpec = []tableExportSpec{
	{"locations", `SELECT id, parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs, is_recently_renovated, renovation_date, site_event_type, created_at, updated_at FROM locations ORDER BY CASE type WHEN 'city' THEN 1 WHEN 'building' THEN 2 WHEN 'site' THEN 3 WHEN 'floor' THEN 4 ELSE 5 END, code`},
	{"vendors", `SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at FROM vendors ORDER BY code`},
	{"racks", `SELECT id, room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, attrs FROM racks ORDER BY code`},
	{"devices", `SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y, d.profile_id, dp.slug AS profile_slug, d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.status, d.version, d.attrs, d.created_at, d.updated_at FROM devices d LEFT JOIN device_profiles dp ON dp.id = d.profile_id ORDER BY d.name`},
	{"interfaces", `SELECT id, device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, ip_addresses, vlan_info, description, peer_interface_id, peer_label, cable_type, cable_color, attrs FROM interfaces ORDER BY device_id, name`},
	{"circuits", `SELECT id, location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, last_failover_sec, last_failover_tested, status, attrs, created_at FROM circuits ORDER BY circuit_code`},
	{"workplace_zones", `SELECT id, location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, attrs FROM workplace_zones ORDER BY name`},
	{"checklist_templates", `SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at FROM checklist_templates ORDER BY code, version`},
	{"inspections", `SELECT id, code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, completed_at, score_pct, summary, attrs, created_at FROM inspections ORDER BY created_at`},
	{"inspection_items", `SELECT id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo, result, measured_value, scanned_code, notes, photo_urls, updated_at FROM inspection_items ORDER BY inspection_id, item_key`},
	{"rectifications", `SELECT id, code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, status, fix_notes, fix_evidence_urls, submitted_by, submitted_at, verified_by, verified_at, verify_notes, escalated_to_hq, created_by, created_at, updated_at FROM rectifications ORDER BY code`},
	{"rectification_transitions", `SELECT id, rectification_id, from_status, to_status, actor, notes, evidence_urls, created_at FROM rectification_transitions ORDER BY created_at`},
	{"incidents", `SELECT id, code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by, created_at FROM incidents ORDER BY code`},
	{"knowledge_qa", `SELECT id, code, category, question, answer_md, tags, device_model, carrier, source_incident_id, wiki_url, created_by, updated_by, created_at, updated_at FROM knowledge_qa ORDER BY code`},
	{"monthly_report_snapshots", `SELECT id, month, version, scope_key, generated_by, title, markdown, stats_json, created_at FROM monthly_report_snapshots ORDER BY month, version`},
	{"wiki_sync_pages", `SELECT doc_key, section, title, content_hash, markdown, external_url, current_version, last_synced_at, synced_by FROM wiki_sync_pages ORDER BY doc_key`},
	{"wiki_page_versions", `SELECT id, doc_key, version, section, title, content_hash, markdown, synced_by, change_summary, created_at FROM wiki_page_versions ORDER BY doc_key, version`},
	{"cables", `SELECT id, label, cable_type, color, a_device_id, a_port_name, b_device_id, b_port_name, length_m, verified_in_field, notes, created_at FROM cables ORDER BY label`},
	{"power_feeds", `SELECT id, device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker FROM power_feeds ORDER BY device_id, feed_slot`},
	{"peripheral_printers", `SELECT id, location_id, name, model, ip_address, fault_count_30d, jam_count_30d, offline_minutes_30d, availability_pct, status, last_checked_at FROM peripheral_printers ORDER BY name`},
}

func computeTablesChecksum(tables map[string]json.RawMessage) string {
	h := sha256.New()
	var compactBuf bytes.Buffer
	for _, spec := range backupTablesSpec {
		raw, ok := tables[spec.name]
		if !ok {
			continue
		}
		h.Write([]byte(spec.name))
		h.Write([]byte(":"))
		compactBuf.Reset()
		if json.Compact(&compactBuf, raw) == nil {
			h.Write(compactBuf.Bytes())
		} else {
			h.Write(raw)
		}
		h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ExportFullBackup creates a complete, credential-sanitized JSON snapshot of all DCIM & governance tables
// using a single pgx.Batch roundtrip instead of 20 sequential queries.
func (s *PGStore) ExportFullBackup(ctx context.Context, exportedBy string) (*BackupBundle, error) {
	bundle := &BackupBundle{
		SchemaVersion: "siteward-backup-v2",
		ExportedAt:    time.Now().In(ShanghaiLoc).Format(time.RFC3339),
		ExportedBy:    exportedBy,
		Counts:        make(map[string]int),
		Tables:        make(map[string]json.RawMessage),
	}

	batch := &pgx.Batch{}
	for _, spec := range backupTablesSpec {
		q := fmt.Sprintf(`SELECT COALESCE(json_agg(t), '[]'::json)::text, count(*) FROM (%s) t`, spec.sql)
		batch.Queue(q)
	}
	br := s.Pool.SendBatch(ctx, batch)
	defer func() { _ = br.Close() }()

	for _, spec := range backupTablesSpec {
		var rawStr string
		var cnt int
		if err := br.QueryRow().Scan(&rawStr, &cnt); err != nil {
			return nil, fmt.Errorf("export table %s: %w", spec.name, err)
		}
		bundle.Counts[spec.name] = cnt
		bundle.Tables[spec.name] = json.RawMessage(rawStr)
	}
	bundle.SHA256 = computeTablesChecksum(bundle.Tables)
	return bundle, nil
}

// EncodeBackupJSON serializes BackupBundle without HTML-escaping <, >, & so compacted table checksums stay byte-exact.
func EncodeBackupJSON(bundle *BackupBundle) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(bundle); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// BuildFullBackupZIPBytes generates an all-in-one disaster recovery + spreadsheet + Markdown Wiki archive.
func (s *PGStore) BuildFullBackupZIPBytes(ctx context.Context, exportedBy string, telemetryEnabled bool) ([]byte, error) {
	bundle, err := s.ExportFullBackup(ctx, exportedBy)
	if err != nil {
		return nil, err
	}
	manifestJSON, err := EncodeBackupJSON(bundle)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	if w, err := zw.Create("backup_manifest.json"); err != nil {
		return nil, err
	} else if _, err := w.Write(manifestJSON); err != nil {
		return nil, err
	}

	csvDefs := []struct {
		file    string
		headers []string
		sql     string
	}{
		{"csv/locations_sites.csv", []string{"类型", "编码", "名称", "近期改造", "变更类型"},
			`SELECT type, code, name, is_recently_renovated::text, site_event_type FROM locations ORDER BY type, code`},
		{"csv/racks.csv", []string{"机房编码", "机柜编码", "机柜名称", "总U数", "额定功率W"},
			`SELECT l.code, r.code, r.name, r.u_height, r.rated_power_w FROM racks r JOIN locations l ON l.id = r.room_id ORDER BY l.code, r.code`},
		{"csv/devices.csv", []string{"机房", "机柜", "设备名称", "类型", "厂商", "型号", "管理IP", "资产编号", "状态", "维保到期"},
			`SELECT l.name, COALESCE(rk.code,'独立安装'), d.name, dp.category, dp.vendor, dp.model, d.mgmt_ip, d.asset_tag, d.status, COALESCE(d.attrs->>'warranty_expire','') FROM devices d JOIN locations l ON l.id = d.room_id JOIN device_profiles dp ON dp.id = d.profile_id LEFT JOIN racks rk ON rk.id = d.rack_id ORDER BY l.code, d.name`},
		{"csv/vendors.csv", []string{"编码", "名称", "服务类型", "联系人", "电话", "SLA小时"},
			`SELECT code, name, service_type, contact_name, contact_phone, sla_hours FROM vendors ORDER BY code`},
		{"csv/circuits.csv", []string{"职场", "运营商", "专线号", "角色", "带宽Mbps", "合同到期", "状态"},
			`SELECT l.name, c.carrier, c.circuit_code, c.role, c.bandwidth_mbps, COALESCE(c.contract_expire::text,''), c.status FROM circuits c JOIN locations l ON l.id = c.location_id ORDER BY c.circuit_code`},
		{"csv/rectifications.csv", []string{"单号", "职场", "标题", "风险等级", "责任人", "期限", "状态", "复验结论"},
			`SELECT r.code, l.name, r.title, r.risk_level, r.owner_name, r.due_date::text, r.status, r.verify_notes FROM rectifications r JOIN locations l ON l.id = r.location_id ORDER BY r.code`},
		{"csv/incidents.csv", []string{"单号", "职场", "级别", "分类", "运营商", "型号", "中断分钟", "影响工位", "标题"},
			`SELECT i.code, l.name, i.severity, i.category, i.carrier, i.device_model, i.downtime_minutes, i.affected_workstations, i.title FROM incidents i JOIN locations l ON l.id = i.location_id ORDER BY i.code`},
		{"csv/knowledge_qa.csv", []string{"编号", "分类", "型号", "运营商", "问题", "解答"},
			`SELECT code, category, device_model, carrier, question, answer_md FROM knowledge_qa ORDER BY code`},
		{"csv/printers.csv", []string{"职场", "打印机名称", "型号", "IP", "30天卡纸", "可用率%", "状态"},
			`SELECT l.name, p.name, p.model, p.ip_address, p.jam_count_30d, p.availability_pct, p.status FROM peripheral_printers p JOIN locations l ON l.id = p.location_id ORDER BY p.name`},
	}

	csvBatch := &pgx.Batch{}
	for _, cd := range csvDefs {
		csvBatch.Queue(cd.sql)
	}
	csvBR := s.Pool.SendBatch(ctx, csvBatch)
	for _, cd := range csvDefs {
		rows, qErr := csvBR.Query()
		if qErr != nil {
			continue
		}
		var cbuf bytes.Buffer
		cbuf.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(&cbuf)
		_ = cw.Write(cd.headers)
		for rows.Next() {
			vals, vErr := rows.Values()
			if vErr != nil {
				continue
			}
			rec := make([]string, len(vals))
			for i, v := range vals {
				if v != nil {
					rec[i] = fmt.Sprint(v)
				}
			}
			_ = cw.Write(rec)
		}
		rows.Close()
		cw.Flush()
		w, err := zw.Create(cd.file)
		if err != nil {
			_ = csvBR.Close()
			return nil, err
		}
		if _, err := w.Write(cbuf.Bytes()); err != nil {
			_ = csvBR.Close()
			return nil, err
		}
	}
	_ = csvBR.Close()

	docs, err := s.BuildWikiDocuments(ctx, "admin", "global", nil, telemetryEnabled)
	if err == nil {
		for _, d := range docs {
			w, err := zw.Create("wiki/" + d.DocKey + ".md")
			if err != nil {
				return nil, err
			}
			if _, err := w.Write([]byte(d.Markdown)); err != nil {
				return nil, err
			}
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ParseBackupPayload extracts BackupBundle from either a raw JSON manifest or a .zip archive containing backup_manifest.json.
func ParseBackupPayload(raw []byte) (*BackupBundle, error) {
	const maxManifestBytes = 64 << 20 // 64 MiB uncompressed limit (Zip Bomb protection)
	jsonBytes := raw
	if len(raw) >= 4 && raw[0] == 'P' && raw[1] == 'K' {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, fmt.Errorf("invalid zip archive: %w", err)
		}
		found := false
		for _, f := range zr.File {
			if f.Name == "backup_manifest.json" || strings.HasSuffix(f.Name, "/backup_manifest.json") {
				if f.UncompressedSize64 > maxManifestBytes {
					return nil, fmt.Errorf("invalid backup manifest: exceeds %d MiB safety limit", maxManifestBytes>>20)
				}
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				limited, readErr := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
				_ = rc.Close()
				if readErr != nil {
					return nil, fmt.Errorf("read backup manifest failed: %w", readErr)
				}
				if len(limited) > maxManifestBytes {
					return nil, fmt.Errorf("invalid backup manifest: exceeds %d MiB safety limit", maxManifestBytes>>20)
				}
				jsonBytes = limited
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("zip backup missing backup_manifest.json")
		}
	}

	var bundle BackupBundle
	if err := json.Unmarshal(jsonBytes, &bundle); err != nil {
		return nil, fmt.Errorf("invalid backup json: %w", err)
	}
	if bundle.SchemaVersion != "siteward-backup-v2" {
		return nil, fmt.Errorf("unsupported schema_version %q", bundle.SchemaVersion)
	}
	if strings.TrimSpace(bundle.SHA256) == "" {
		return nil, fmt.Errorf("missing backup checksum")
	}
	actual := computeTablesChecksum(bundle.Tables)
	if actual != bundle.SHA256 {
		return nil, fmt.Errorf("backup checksum mismatch (tampered or corrupted)")
	}
	return &bundle, nil
}

// RestoreBackupBundle safely performs non-destructive idempotent upserts across all backed-up tables inside one transaction.
func (s *PGStore) RestoreBackupBundle(ctx context.Context, raw []byte, actor string) (*BackupRestoreResult, error) {
	bundle, err := ParseBackupPayload(raw)
	if err != nil {
		return nil, err
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	res := &BackupRestoreResult{
		SchemaVersion: bundle.SchemaVersion,
		RestoredAt:    time.Now().In(ShanghaiLoc).Format(time.RFC3339),
		RestoredBy:    actor,
		ImportedRows:  make(map[string]int),
	}

	restorePlan := []struct {
		name string
		sql  string
	}{
		{"locations", `
			INSERT INTO locations (id, parent_id, type, code, name, geo_lat, geo_lng, floorplan_cfg, attrs, is_recently_renovated, renovation_date, site_event_type, created_at, updated_at)
			SELECT id, parent_id, type, code, name, geo_lat, geo_lng, COALESCE(floorplan_cfg,'{}'::jsonb), COALESCE(attrs,'{}'::jsonb), COALESCE(is_recently_renovated,false), renovation_date, COALESCE(site_event_type,''), COALESCE(created_at,now()), COALESCE(updated_at,now())
			FROM json_populate_recordset(NULL::locations, $1::json)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, attrs = EXCLUDED.attrs, floorplan_cfg = EXCLUDED.floorplan_cfg, updated_at = now()`},
		{"vendors", `
			INSERT INTO vendors (id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at)
			SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, COALESCE(attrs,'{}'::jsonb), COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::vendors, $1::json)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, contact_phone = EXCLUDED.contact_phone, sla_hours = EXCLUDED.sla_hours, attrs = EXCLUDED.attrs`},
		{"racks", `
			INSERT INTO racks (id, room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, attrs)
			SELECT id, room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, COALESCE(attrs,'{}'::jsonb)
			FROM json_populate_recordset(NULL::racks, $1::json)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, u_height = EXCLUDED.u_height, rated_power_w = EXCLUDED.rated_power_w, attrs = EXCLUDED.attrs`},
		{"devices", `
			INSERT INTO devices (id, room_id, rack_id, u_position, mount_face, room_pos_x, room_pos_y, profile_id, collector_id, name, asset_tag, serial_number, mgmt_ip, status, version, attrs, created_at, updated_at)
			SELECT
				(r->>'id')::uuid, (r->>'room_id')::uuid, NULLIF(r->>'rack_id','')::uuid, NULLIF(r->>'u_position','')::int,
				COALESCE(NULLIF(r->>'mount_face',''),'front'), COALESCE((r->>'room_pos_x')::double precision,0), COALESCE((r->>'room_pos_y')::double precision,0),
				COALESCE(dp.id, NULLIF(r->>'profile_id','')::uuid),
				NULLIF(r->>'collector_id','')::uuid, r->>'name', COALESCE(r->>'asset_tag',''), COALESCE(r->>'serial_number',''),
				COALESCE(r->>'mgmt_ip',''), COALESCE(NULLIF(r->>'status',''),'online'), COALESCE((r->>'version')::int,1),
				COALESCE((r->'attrs')::jsonb,'{}'::jsonb), COALESCE((r->>'created_at')::timestamptz,now()), COALESCE((r->>'updated_at')::timestamptz,now())
			FROM json_array_elements($1::json) AS r
			LEFT JOIN device_profiles dp ON dp.slug = r->>'profile_slug'
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, asset_tag = EXCLUDED.asset_tag, mgmt_ip = EXCLUDED.mgmt_ip, attrs = EXCLUDED.attrs, updated_at = now()`},
		{"interfaces", `
			INSERT INTO interfaces (id, device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, ip_addresses, vlan_info, description, peer_interface_id, peer_label, cable_type, cable_color, attrs)
			SELECT id, device_id, name, COALESCE(if_index,0), COALESCE(NULLIF(port_category,''),'ethernet'), COALESCE(speed_mbps,0), COALESCE(NULLIF(admin_status,''),'up'), COALESCE(NULLIF(oper_status,''),'up'), COALESCE(mac_address,''), COALESCE(ip_addresses,'[]'::jsonb), COALESCE(vlan_info,'{}'::jsonb), COALESCE(description,''), NULL, COALESCE(peer_label,''), COALESCE(cable_type,''), COALESCE(cable_color,''), COALESCE(attrs,'{}'::jsonb)
			FROM json_populate_recordset(NULL::interfaces, $1::json)
			ON CONFLICT (id) DO UPDATE SET description = EXCLUDED.description, peer_label = EXCLUDED.peer_label, cable_type = EXCLUDED.cable_type`},
		{"circuits", `
			INSERT INTO circuits (id, location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, last_failover_sec, last_failover_tested, status, attrs, created_at)
			SELECT id, location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, last_failover_sec, last_failover_tested, status, COALESCE(attrs,'{}'::jsonb), COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::circuits, $1::json)
			ON CONFLICT (id) DO UPDATE SET bandwidth_mbps = EXCLUDED.bandwidth_mbps, status = EXCLUDED.status, contract_expire = EXCLUDED.contract_expire`},
		{"workplace_zones", `
			INSERT INTO workplace_zones (id, location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, attrs)
			SELECT id, location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, COALESCE(attrs,'{}'::jsonb)
			FROM json_populate_recordset(NULL::workplace_zones, $1::json)
			ON CONFLICT (id) DO UPDATE SET workstation_count = EXCLUDED.workstation_count, ups_device_id = EXCLUDED.ups_device_id`},
		{"checklist_templates", `
			INSERT INTO checklist_templates (id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at)
			SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::checklist_templates, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"inspections", `
			INSERT INTO inspections (id, code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, completed_at, score_pct, summary, attrs, created_at)
			SELECT id, code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, completed_at, score_pct, summary, COALESCE(attrs,'{}'::jsonb), COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::inspections, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"inspection_items", `
			INSERT INTO inspection_items (id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo, result, measured_value, scanned_code, notes, photo_urls, updated_at)
			SELECT id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo, result, measured_value, scanned_code, notes, photo_urls, COALESCE(updated_at,now())
			FROM json_populate_recordset(NULL::inspection_items, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"rectifications", `
			INSERT INTO rectifications (id, code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, status, fix_notes, fix_evidence_urls, submitted_by, submitted_at, verified_by, verified_at, verify_notes, escalated_to_hq, created_by, created_at, updated_at)
			SELECT id, code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, status, fix_notes, fix_evidence_urls, submitted_by, submitted_at, verified_by, verified_at, verify_notes, escalated_to_hq, created_by, COALESCE(created_at,now()), COALESCE(updated_at,now())
			FROM json_populate_recordset(NULL::rectifications, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"rectification_transitions", `
			INSERT INTO rectification_transitions (id, rectification_id, from_status, to_status, actor, notes, evidence_urls, created_at)
			SELECT id, rectification_id, from_status, to_status, actor, notes, evidence_urls, COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::rectification_transitions, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"incidents", `
			INSERT INTO incidents (id, code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by, created_at)
			SELECT id, code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by, COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::incidents, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"knowledge_qa", `
			INSERT INTO knowledge_qa (id, code, category, question, answer_md, tags, device_model, carrier, source_incident_id, wiki_url, created_by, updated_by, created_at, updated_at)
			SELECT id, code, category, question, answer_md, tags, device_model, carrier, source_incident_id, wiki_url, created_by, updated_by, COALESCE(created_at,now()), COALESCE(updated_at,now())
			FROM json_populate_recordset(NULL::knowledge_qa, $1::json)
			ON CONFLICT (id) DO UPDATE SET question = EXCLUDED.question, answer_md = EXCLUDED.answer_md, tags = EXCLUDED.tags, updated_at = now()`},
		{"monthly_report_snapshots", `
			INSERT INTO monthly_report_snapshots (id, month, version, scope_key, generated_by, title, markdown, stats_json, created_at)
			SELECT id, month, version, scope_key, generated_by, title, markdown, COALESCE(stats_json,'{}'::jsonb), COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::monthly_report_snapshots, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"wiki_sync_pages", `
			INSERT INTO wiki_sync_pages (doc_key, section, title, content_hash, markdown, external_url, current_version, last_synced_at, synced_by)
			SELECT doc_key, section, title, content_hash, markdown, external_url, COALESCE(current_version,1), COALESCE(last_synced_at,now()), synced_by
			FROM json_populate_recordset(NULL::wiki_sync_pages, $1::json)
			ON CONFLICT (doc_key) DO UPDATE SET markdown = EXCLUDED.markdown, content_hash = EXCLUDED.content_hash, current_version = GREATEST(wiki_sync_pages.current_version, EXCLUDED.current_version), last_synced_at = EXCLUDED.last_synced_at`},
		{"wiki_page_versions", `
			INSERT INTO wiki_page_versions (id, doc_key, version, section, title, content_hash, markdown, synced_by, change_summary, created_at)
			SELECT id, doc_key, version, section, title, content_hash, markdown, synced_by, change_summary, COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::wiki_page_versions, $1::json)
			ON CONFLICT (doc_key, version) DO NOTHING`},
		{"cables", `
			INSERT INTO cables (id, label, cable_type, color, a_device_id, a_port_name, b_device_id, b_port_name, length_m, verified_in_field, notes, created_at)
			SELECT id, label, cable_type, color, a_device_id, a_port_name, b_device_id, b_port_name, length_m, verified_in_field, notes, COALESCE(created_at,now())
			FROM json_populate_recordset(NULL::cables, $1::json)
			ON CONFLICT (id) DO UPDATE SET verified_in_field = EXCLUDED.verified_in_field, notes = EXCLUDED.notes`},
		{"power_feeds", `
			INSERT INTO power_feeds (id, device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker)
			SELECT id, device_id, feed_slot, upstream_ups_id, upstream_pdu_id, COALESCE(circuit_breaker,'')
			FROM json_populate_recordset(NULL::power_feeds, $1::json)
			ON CONFLICT (id) DO NOTHING`},
		{"peripheral_printers", `
			INSERT INTO peripheral_printers (id, location_id, name, model, ip_address, fault_count_30d, jam_count_30d, offline_minutes_30d, availability_pct, status, last_checked_at)
			SELECT id, location_id, name, model, ip_address, fault_count_30d, jam_count_30d, offline_minutes_30d, availability_pct, status, COALESCE(last_checked_at,now())
			FROM json_populate_recordset(NULL::peripheral_printers, $1::json)
			ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status, availability_pct = EXCLUDED.availability_pct`},
	}

	type queuedStep struct {
		name string
	}
	var queued []queuedStep
	restoreBatch := &pgx.Batch{}
	for _, step := range restorePlan {
		rawTbl, ok := bundle.Tables[step.name]
		if !ok || len(rawTbl) == 0 || string(rawTbl) == "[]" || string(rawTbl) == "null" {
			res.ImportedRows[step.name] = 0
			continue
		}
		restoreBatch.Queue(step.sql, string(rawTbl))
		queued = append(queued, queuedStep{name: step.name})
	}
	if len(queued) > 0 {
		br := tx.SendBatch(ctx, restoreBatch)
		for _, qs := range queued {
			tag, execErr := br.Exec()
			if execErr != nil {
				_ = br.Close()
				return nil, fmt.Errorf("restore %s: %w", qs.name, execErr)
			}
			n := int(tag.RowsAffected())
			res.ImportedRows[qs.name] = n
			res.TotalApplied += n
		}
		_ = br.Close()
	}

	// Second pass for self-referencing peer_interface_id links + sequence advances + audit in 1 batch
	postBatch := &pgx.Batch{}
	if rawIfs, ok := bundle.Tables["interfaces"]; ok && len(rawIfs) > 0 && string(rawIfs) != "[]" {
		postBatch.Queue(`
			UPDATE interfaces i
			SET peer_interface_id = NULLIF(r->>'peer_interface_id','')::uuid
			FROM json_array_elements($1::json) AS r
			WHERE i.id = (r->>'id')::uuid AND NULLIF(r->>'peer_interface_id','') IS NOT NULL`, string(rawIfs))
	}
	for _, seq := range []struct {
		seqName string
		tbl     string
	}{
		{"seq_inspection_code", "inspections"},
		{"seq_rectification_code", "rectifications"},
		{"seq_incident_code", "incidents"},
		{"seq_qa_code", "knowledge_qa"},
		{"seq_plan_code", "inspection_plans"},
	} {
		postBatch.Queue(fmt.Sprintf(
			`SELECT setval('%s', GREATEST((SELECT last_value FROM %s), 1001 + (SELECT count(*) FROM %s)::bigint))`,
			seq.seqName, seq.seqName, seq.tbl))
	}
	diffBytes, _ := json.Marshal(map[string]any{"total_applied": res.TotalApplied, "tables": len(res.ImportedRows)})
	postBatch.Queue(`INSERT INTO audit_logs (actor, action, entity_type, entity_id, diff) VALUES ($1, 'backup_restored', 'system', 'backup_manifest', $2)`, actor, diffBytes)
	postBR := tx.SendBatch(ctx, postBatch)
	_ = postBR.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	_ = s.SyncLocationLtreePaths(ctx)
	return res, nil
}

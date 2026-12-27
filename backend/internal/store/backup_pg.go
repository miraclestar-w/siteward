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
	Files         map[string][]byte          `json:"files,omitempty"`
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
	{"device_profiles", `SELECT id,slug,category,vendor,model,u_size,is_full_depth,rated_power_w,specs,front_image_url,rear_image_url,port_layout,collect_template,custom_schema,created_at,source,is_customized,is_archived,weight_kg,airflow,power_inputs,eos_date,eol_date,updated_at,form_factor FROM device_profiles ORDER BY slug`},
	{"collectors", `SELECT id,location_id,code,name,mode,ha_role,status,version,last_heartbeat,config_hash FROM collectors ORDER BY code`},
	{"vendors", `SELECT id, code, name, service_type, contact_name, contact_phone, sla_hours, attrs, created_at FROM vendors ORDER BY code`},
	{"racks", `SELECT id, room_id, code, name, u_height, width_mm, depth_mm, rated_power_w, pos_x, pos_y, pos_z, rotation_deg, max_load_kg, attrs FROM racks ORDER BY code`},
	{"devices", `SELECT d.id, d.room_id, d.rack_id, d.u_position, d.mount_face, d.room_pos_x, d.room_pos_y, d.profile_id, dp.slug AS profile_slug, d.collector_id, d.name, d.asset_tag, d.serial_number, d.mgmt_ip, d.status, d.version, d.attrs, d.created_at, d.updated_at FROM devices d LEFT JOIN device_profiles dp ON dp.id = d.profile_id ORDER BY d.name`},
	{"interfaces", `SELECT id, device_id, name, if_index, port_category, speed_mbps, admin_status, oper_status, mac_address, ip_addresses, vlan_info, description, peer_interface_id, peer_label, cable_type, cable_color, attrs FROM interfaces ORDER BY device_id, name`},
	{"circuits", `SELECT id, location_id, vendor_id, carrier, circuit_code, role, bandwidth_mbps, gateway_device_id, gateway_interface, contract_expire, last_failover_sec, last_failover_tested, status, attrs, created_at FROM circuits ORDER BY circuit_code`},
	{"workplace_zones", `SELECT id, location_id, name, workstation_count, ups_device_id, target_runtime_min, actual_runtime_min, attrs FROM workplace_zones ORDER BY name`},
	{"checklist_templates", `SELECT id, code, name, category, version, status, description, items, created_by, approved_by, approved_at, created_at FROM checklist_templates ORDER BY code, version`},
	{"inspections", `SELECT id, code, location_id, template_id, inspection_type, schedule_reason, status, inspector, scheduled_date, completed_at, score_pct, summary, attrs, created_at FROM inspections ORDER BY created_at`},
	{"inspection_items", `SELECT id, inspection_id, item_key, category, title, target, method, pass_criteria, require_photo, result, measured_value, scanned_code, notes, photo_urls, updated_at FROM inspection_items ORDER BY inspection_id, item_key`},
	{"rectifications", `SELECT id, code, location_id, inspection_id, inspection_item_id, device_id, title, description, impact_scope, risk_level, owner_name, vendor_id, due_date, verify_criteria, status, fix_notes, fix_evidence_urls, submitted_by, submitted_at, verified_by, verified_at, verify_notes, escalated_to_hq, created_by, created_at, updated_at FROM rectifications ORDER BY code`},
	{"rectification_transitions", `SELECT id, rectification_id, from_status, to_status, actor, notes, evidence_urls, created_at FROM rectification_transitions ORDER BY created_at`},
	{"events", `SELECT id,occurred_at,resolved_at,location_id,device_id,device_name,interface_id,if_name,event_type,severity,source,summary,detail,acked_by,acked_at,notified_at,dedup_key,hit_count,suppressed FROM events ORDER BY id`},
	{"events_archive", `SELECT id,occurred_at,resolved_at,location_id,device_id,device_name,interface_id,if_name,event_type,severity,source,summary,detail,acked_by,acked_at,notified_at,dedup_key,hit_count,suppressed FROM events_archive ORDER BY id, occurred_at`},
	{"incidents", `SELECT id, code, location_id, device_id, circuit_id, vendor_id, zone_id, profile_id, related_event_id, title, severity, category, carrier, device_model, affected_workstations, started_at, recovered_at, downtime_minutes, root_cause, action_items, hq_coordination_note, created_by, created_at FROM incidents ORDER BY code`},
	{"knowledge_qa", `SELECT id, code, category, question, answer_md, tags, device_model, carrier, source_incident_id, wiki_url, created_by, updated_by, created_at, updated_at FROM knowledge_qa ORDER BY code`},
	{"monthly_report_snapshots", `SELECT id, month, version, scope_key, generated_by, title, markdown, stats_json, created_at FROM monthly_report_snapshots ORDER BY month, version`},
	{"wiki_sync_pages", `SELECT doc_key, section, title, content_hash, markdown, external_url, current_version, last_synced_at, synced_by, manual_override FROM wiki_sync_pages ORDER BY doc_key`},
	{"wiki_page_versions", `SELECT id, doc_key, version, section, title, content_hash, markdown, synced_by, change_summary, created_at FROM wiki_page_versions ORDER BY doc_key, version`},
	{"cables", `SELECT id, label, cable_type, color, a_device_id, a_port_name, b_device_id, b_port_name, length_m, verified_in_field, notes, created_at FROM cables ORDER BY label`},
	{"power_feeds", `SELECT id, device_id, feed_slot, upstream_ups_id, upstream_pdu_id, circuit_breaker FROM power_feeds ORDER BY device_id, feed_slot`},
	{"inspection_plans", `SELECT * FROM inspection_plans ORDER BY created_at`},
	{"inspection_plan_items", `SELECT * FROM inspection_plan_items ORDER BY id`},
	{"attachments", `SELECT * FROM attachments ORDER BY id`},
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
		SchemaVersion: "siteward-backup-v3",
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
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY`); err != nil {
		return nil, err
	}
	br := tx.SendBatch(ctx, batch)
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
	if err := br.Close(); err != nil {
		return nil, err
	}
	if err := s.exportBackupFiles(bundle); err != nil {
		return nil, err
	}
	bundle.SHA256 = backupChecksum(bundle)
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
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
	if buf.Len() > 64<<20 {
		return nil, fmt.Errorf("backup manifest exceeds 64 MiB")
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
			_ = csvBR.Close()
			return nil, qErr
		}
		var cbuf bytes.Buffer
		cbuf.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(&cbuf)
		_ = cw.Write(cd.headers)
		for rows.Next() {
			vals, vErr := rows.Values()
			if vErr != nil {
				rows.Close()
				_ = csvBR.Close()
				return nil, vErr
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
	if err := csvBR.Close(); err != nil {
		return nil, err
	}

	docs, err := s.BuildWikiDocuments(ctx, "admin", "global", nil, telemetryEnabled)
	if err != nil {
		return nil, err
	}
	{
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

	for _, name := range sortedBackupFileNames(bundle.Files) {
		w, err := zw.Create("files/" + name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(bundle.Files[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > 64<<20 {
		return nil, fmt.Errorf("backup archive exceeds the 64 MiB restore payload limit")
	}
	return buf.Bytes(), nil
}

// ParseBackupPayload extracts BackupBundle from either a raw JSON manifest or a .zip archive containing backup_manifest.json.
func ParseBackupPayload(raw []byte) (*BackupBundle, error) {
	const maxManifestBytes = 64 << 20 // 64 MiB uncompressed limit (Zip Bomb protection)
	if len(raw) > 64<<20 {
		return nil, fmt.Errorf("backup payload exceeds 64 MiB")
	}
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
	if bundle.SchemaVersion != "siteward-backup-v2" && bundle.SchemaVersion != "siteward-backup-v3" {
		return nil, fmt.Errorf("unsupported schema_version %q", bundle.SchemaVersion)
	}
	if strings.TrimSpace(bundle.SHA256) == "" {
		return nil, fmt.Errorf("missing backup checksum")
	}
	actual := backupChecksum(&bundle)
	if actual != bundle.SHA256 {
		return nil, fmt.Errorf("backup checksum mismatch (tampered or corrupted)")
	}
	if err := validateBackupBundle(&bundle); err != nil {
		return nil, err
	}
	return &bundle, nil
}

// RestoreBackupBundle preflights dependencies and restores without overwriting target objects in one transaction.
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

	if err := lockBackupTables(ctx, tx); err != nil {
		return nil, err
	}
	if _, err := prepareBackupRestore(ctx, tx, bundle); err != nil {
		return nil, err
	}
	return s.restoreBackupV3(ctx, tx, bundle, actor, res)
}

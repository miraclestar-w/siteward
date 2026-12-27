package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type backupRow map[string]any

// Only these exported relationships may be resolved. In particular, a legacy
// collector/event UUID or number alone never proves the identity of a target row.
var backupReferences = map[string]map[string]string{
	"locations":                 {"parent_id": "locations"},
	"collectors":                {"location_id": "locations"},
	"racks":                     {"room_id": "locations"},
	"devices":                   {"room_id": "locations", "rack_id": "racks", "profile_id": "device_profiles", "collector_id": "collectors"},
	"interfaces":                {"device_id": "devices", "peer_interface_id": "interfaces"},
	"circuits":                  {"location_id": "locations", "vendor_id": "vendors", "gateway_device_id": "devices"},
	"workplace_zones":           {"location_id": "locations", "ups_device_id": "devices"},
	"inspections":               {"location_id": "locations", "template_id": "checklist_templates"},
	"inspection_items":          {"inspection_id": "inspections"},
	"rectifications":            {"location_id": "locations", "inspection_id": "inspections", "inspection_item_id": "inspection_items", "device_id": "devices", "vendor_id": "vendors"},
	"rectification_transitions": {"rectification_id": "rectifications"},
	"events":                    {"location_id": "locations", "device_id": "devices", "interface_id": "interfaces"},
	"events_archive":            {"location_id": "locations", "device_id": "devices", "interface_id": "interfaces"},
	"incidents":                 {"location_id": "locations", "device_id": "devices", "circuit_id": "circuits", "vendor_id": "vendors", "zone_id": "workplace_zones", "profile_id": "device_profiles", "related_event_id": "events"},
	"knowledge_qa":              {"source_incident_id": "incidents"},
	"cables":                    {"a_device_id": "devices", "b_device_id": "devices"},
	"power_feeds":               {"device_id": "devices", "upstream_ups_id": "devices", "upstream_pdu_id": "devices"},
	"inspection_plan_items":     {"plan_id": "inspection_plans", "location_id": "locations", "inspection_id": "inspections"},
	"attachments":               {"location_id": "locations", "vendor_id": "vendors"},
	"peripheral_printers":       {"location_id": "locations"},
}

var backupKeys = map[string][]string{
	"locations": {"code"}, "device_profiles": {"slug"}, "collectors": {"code"}, "vendors": {"code"},
	"racks": {"room_id", "code"}, "interfaces": {"device_id", "name"}, "circuits": {"location_id", "circuit_code"},
	"checklist_templates": {"code", "version"}, "inspections": {"code"}, "inspection_items": {"inspection_id", "item_key"},
	"rectifications": {"code"}, "incidents": {"code"}, "knowledge_qa": {"code"}, "inspection_plans": {"code"},
	"monthly_report_snapshots": {"month", "scope_key", "version"}, "wiki_sync_pages": {"doc_key"},
	"wiki_page_versions": {"doc_key", "version"}, "power_feeds": {"device_id", "feed_slot"},
}

var backupRequiredReferences = map[string]map[string]bool{
	"collectors": {"location_id": true}, "racks": {"room_id": true}, "devices": {"room_id": true, "profile_id": true}, "interfaces": {"device_id": true}, "circuits": {"location_id": true}, "workplace_zones": {"location_id": true}, "inspections": {"location_id": true, "template_id": true}, "inspection_items": {"inspection_id": true}, "rectifications": {"location_id": true}, "rectification_transitions": {"rectification_id": true}, "incidents": {"location_id": true}, "cables": {"a_device_id": true, "b_device_id": true}, "power_feeds": {"device_id": true}, "inspection_plan_items": {"plan_id": true, "location_id": true}, "peripheral_printers": {"location_id": true},
}

func decodeBackupRows(raw []byte, rows *[]backupRow) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(rows)
}

func backupID(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func backupComparable(row backupRow, event bool) backupRow {
	result := backupRow{}
	for key, value := range row {
		if key == "id" || key == "profile_slug" || key == "machine_token" {
			continue
		}
		if !event && (key == "created_at" || key == "updated_at" || key == "last_synced_at") {
			continue
		}
		if s, ok := value.(string); ok {
			if stamp, err := time.Parse(time.RFC3339Nano, s); err == nil {
				value = stamp.UTC().Format(time.RFC3339Nano)
			}
		}
		result[key] = value
	}
	return result
}

func backupMatches(source, target backupRow, keys []string) bool {
	for _, key := range keys {
		if !reflect.DeepEqual(source[key], target[key]) {
			return false
		}
	}
	return true
}

func backupCompatible(table string, source, target backupRow) bool {
	if table == "collectors" {
		return backupMatches(source, target, []string{"code", "location_id", "name", "mode", "ha_role"})
	}
	a, b := backupComparable(source, table == "events" || table == "events_archive"), backupComparable(target, table == "events" || table == "events_archive")
	// A built-in slug denotes the same catalog model, while a customized model
	// must match all backed-up fields. Existing target records are never updated.
	if table == "device_profiles" && source["source"] == "builtin" && target["source"] == "builtin" && source["is_customized"] != true && target["is_customized"] != true {
		return backupMatches(a, b, []string{"slug", "category", "vendor", "model"})
	}
	for key, value := range a {
		if !reflect.DeepEqual(value, b[key]) {
			return false
		}
	}
	return true
}

// prepareBackupRestore reads the entire package and the locked target before
// the first INSERT. It also remaps references to objects identified by keys.
func prepareBackupRestore(ctx context.Context, tx pgx.Tx, bundle *BackupBundle) (map[string][]backupRow, error) {
	rowsByTable := map[string][]backupRow{}
	targets := map[string][]backupRow{}
	ids := map[string]map[string]any{}
	for _, spec := range backupTablesSpec {
		rowsByTable[spec.name] = nil
		if raw, ok := bundle.Tables[spec.name]; ok {
			var decoded []backupRow
			if err := decodeBackupRows(raw, &decoded); err != nil {
				return nil, fmt.Errorf("invalid backup table %s", spec.name)
			}
			rowsByTable[spec.name] = decoded
		}
		ids[spec.name] = map[string]any{}
		for _, row := range rowsByTable[spec.name] {
			id := backupID(row["id"])
			if spec.name == "wiki_sync_pages" {
				id = backupID(row["doc_key"])
			}
			if id == "" {
				return nil, fmt.Errorf("missing identity in %s", spec.name)
			}
			duplicateKey := id
			if spec.name == "events_archive" {
				duplicateKey += "/" + backupID(row["occurred_at"])
			}
			if _, ok := ids[spec.name][duplicateKey]; ok {
				return nil, fmt.Errorf("duplicate identity in %s", spec.name)
			}
			ids[spec.name][duplicateKey] = row["id"]
		}
		var raw []byte
		query := "SELECT COALESCE(jsonb_agg(t),'[]'::jsonb) FROM " + pgx.Identifier{spec.name}.Sanitize() + " t"
		if err := tx.QueryRow(ctx, query).Scan(&raw); err != nil {
			return nil, err
		}
		var decoded []backupRow
		if err := decodeBackupRows(raw, &decoded); err != nil {
			return nil, err
		}
		targets[spec.name] = decoded
	}
	// Resolve all location codes first so parent ordering in hand-made JSON is irrelevant.
	for _, row := range rowsByTable["locations"] {
		for _, target := range targets["locations"] {
			if row["code"] == target["code"] {
				ids["locations"][backupID(row["id"])] = target["id"]
			}
		}
	}
	// Legacy packages can resolve profiles only through their exported slug.
	if bundle.SchemaVersion == "siteward-backup-v2" {
		for _, row := range rowsByTable["devices"] {
			old := backupID(row["profile_id"])
			if _, ok := ids["device_profiles"][old]; ok {
				continue
			}
			var found any
			for _, target := range targets["device_profiles"] {
				if backupID(row["profile_slug"]) != "" && row["profile_slug"] == target["slug"] {
					found = target["id"]
				}
			}
			if found == nil {
				return nil, fmt.Errorf("missing legacy profile slug")
			}
			ids["device_profiles"][old] = found
		}
	}
	var nextEvent int64
	if err := tx.QueryRow(ctx, `SELECT GREATEST(COALESCE((SELECT max(id) FROM events),0),COALESCE((SELECT max(id) FROM events_archive),0))`).Scan(&nextEvent); err != nil {
		return nil, err
	}

	for _, spec := range backupTablesSpec {
		table := spec.name
		if table == "interfaces" {
			for _, row := range rowsByTable[table] {
				device, ok := ids["devices"][backupID(row["device_id"])]
				if !ok {
					return nil, fmt.Errorf("missing interface device")
				}
				for _, target := range targets[table] {
					if device == target["device_id"] && row["name"] == target["name"] {
						ids[table][backupID(row["id"])] = target["id"]
					}
				}
			}
		}
		packageKeys := map[string]bool{}
		for _, row := range rowsByTable[table] {
			old := backupID(row["id"])
			if table == "wiki_sync_pages" {
				old = backupID(row["doc_key"])
			}
			if table == "events_archive" {
				old += "/" + backupID(row["occurred_at"])
			}
			for field, ref := range backupReferences[table] {
				key := backupID(row[field])
				if key == "" && backupRequiredReferences[table][field] {
					return nil, fmt.Errorf("missing required backup reference %s.%s", table, field)
				}
				if key == "" {
					continue
				}
				mapped, ok := ids[ref][key]
				if !ok {
					return nil, fmt.Errorf("missing backup reference %s.%s", table, field)
				}
				row[field] = mapped
			}
			event := table == "events" || table == "events_archive"
			var match backupRow
			for _, target := range targets[table] {
				byKey := len(backupKeys[table]) > 0 && backupMatches(row, target, backupKeys[table])
				if event {
					byKey = backupCompatible(table, row, target)
				}
				if byKey {
					if match != nil {
						return nil, fmt.Errorf("ambiguous identity in %s", table)
					}
					if !backupCompatible(table, row, target) {
						return nil, fmt.Errorf("conflicting target object in %s", table)
					}
					match = target
				}
				if !event && row["id"] != nil && row["id"] == target["id"] && !backupCompatible(table, row, target) {
					return nil, fmt.Errorf("conflicting target ID in %s", table)
				}
			}
			if match != nil {
				if table != "wiki_sync_pages" {
					row["id"] = match["id"]
					ids[table][old] = match["id"]
				}

			} else if event {
				nextEvent++
				row["id"] = json.Number(strconv.FormatInt(nextEvent, 10))
				ids[table][old] = row["id"]
			}
			if keys := backupKeys[table]; len(keys) > 0 {
				var values []any
				for _, key := range keys {
					values = append(values, row[key])
				}
				encoded, _ := json.Marshal(values)
				if packageKeys[string(encoded)] {
					return nil, fmt.Errorf("duplicate key in %s", table)
				}
				packageKeys[string(encoded)] = true
			}
		}
	}
	// Topologically sort locations to allow non-deferrable parent FKs.
	var ordered []backupRow
	remaining := rowsByTable["locations"]
	seen := map[string]bool{}
	for _, row := range targets["locations"] {
		seen[backupID(row["id"])] = true
	}
	for _, row := range remaining {
		delete(seen, backupID(row["id"]))
	}
	for len(remaining) > 0 {
		var pending []backupRow
		for _, row := range remaining {
			parent := backupID(row["parent_id"])
			if parent == "" || seen[parent] {
				ordered = append(ordered, row)
				seen[backupID(row["id"])] = true
			} else {
				pending = append(pending, row)
			}
		}
		if len(pending) == len(remaining) {
			return nil, fmt.Errorf("cyclic location dependencies")
		}
		remaining = pending
	}
	rowsByTable["locations"] = ordered
	for table, rows := range rowsByTable {
		raw, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		bundle.Tables[table] = raw
	}
	return rowsByTable, nil
}

// restartBackupSequence uses transactional DDL: unlike setval, a failed restore
// rolls the sequence change back along with the rows.
func restartBackupSequence(ctx context.Context, tx pgx.Tx, name string, minimum int64) error {
	var last int64
	if err := tx.QueryRow(ctx, "SELECT last_value FROM "+pgx.Identifier{name}.Sanitize()).Scan(&last); err != nil {
		return err
	}
	if minimum <= last {
		minimum = last + 1
	}
	_, err := tx.Exec(ctx, "ALTER SEQUENCE "+pgx.Identifier{name}.Sanitize()+" RESTART WITH "+strconv.FormatInt(minimum, 10))
	return err
}

func lockBackupTables(ctx context.Context, tx pgx.Tx) error {
	var names []string
	for _, spec := range backupTablesSpec {
		names = append(names, pgx.Identifier{spec.name}.Sanitize())
	}
	sort.Strings(names)
	_, err := tx.Exec(ctx, "LOCK TABLE "+strings.Join(names, ",")+" IN SHARE ROW EXCLUSIVE MODE")
	return err
}

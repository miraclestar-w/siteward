package store

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dcim/internal/testpg"
	"github.com/jackc/pgx/v5"
)

func newBackupFixtureDatabase(t *testing.T, admin *PGStore, ctx context.Context) *PGStore {
	t.Helper()
	var suffix string
	if err := admin.Pool.QueryRow(ctx, `SELECT replace(gen_random_uuid()::text,'-','')`).Scan(&suffix); err != nil {
		t.Fatal(err)
	}
	name := "siteward_backup_" + suffix + "_test"
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Pool.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	marker := "siteward:test:" + os.Getenv("TEST_PG_MARKER")
	if _, err := admin.Pool.Exec(ctx, "COMMENT ON DATABASE "+quoted+" IS '"+strings.ReplaceAll(marker, "'", "''")+"'"); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + name
	pg, err := NewPGStore(ctx, dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pg.Close()
		// DROP DATABASE may wait for a checkpoint under full-suite I/O load.
		cleanup, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if _, err := admin.Pool.Exec(cleanup, "DROP DATABASE IF EXISTS "+quoted+" WITH (FORCE)"); err != nil {
			t.Errorf("could not remove backup fixture database: %v", err)
		}
	})
	var migrationFiles []string
	for _, name := range DefaultMigrationFiles {
		if name < "020_" {
			migrationFiles = append(migrationFiles, name)
		}
	}
	if err := pg.RunMigrations(ctx, "../../migrations", migrationFiles); err != nil {
		t.Fatal(err)
	}
	pg.BackupUploadDir = t.TempDir()
	return pg
}

func TestLiveBackupRestoresDependenciesAndFilesIntoDifferentDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	admin, err := NewPGStore(ctx, testpg.DSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	source := newBackupFixtureDatabase(t, admin, ctx)
	target := newBackupFixtureDatabase(t, admin, ctx)
	var room, profileID, collector, rack, device, eventID string
	mustID := func(query string, args ...any) string {
		t.Helper()
		var id string
		if err := source.Pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	room = mustID(`INSERT INTO locations(type,code,name) VALUES('room','BACKUP-ROOM','Backup Fixture') RETURNING id::text`)
	profileID = mustID(`INSERT INTO device_profiles(slug,category,vendor,model,source,is_customized,rated_power_w) VALUES('backup-fixture-profile','switch','Fixture','Model','custom',true,180) RETURNING id::text`)
	collector = mustID(`INSERT INTO collectors(location_id,code,name,mode) VALUES($1,'BACKUP-COLLECTOR','Fixture','central') RETURNING id::text`, room)
	rack = mustID(`INSERT INTO racks(room_id,code,name,max_load_kg) VALUES($1,'BACKUP-RACK','Fixture',1777) RETURNING id::text`, room)
	device = mustID(`INSERT INTO devices(room_id,rack_id,u_position,profile_id,collector_id,name) VALUES($1,$2,1,$3,$4,'Fixture Device') RETURNING id::text`, room, rack, profileID, collector)
	port := mustID(`INSERT INTO interfaces(device_id,name,port_category) VALUES($1,'port-1','ethernet') RETURNING id::text`, device)
	peer := mustID(`INSERT INTO interfaces(device_id,name,port_category,peer_interface_id) VALUES($1,'port-2','ethernet',$2) RETURNING id::text`, device, port)
	if _, err := source.Pool.Exec(ctx, `UPDATE interfaces SET peer_interface_id=$2 WHERE id=$1`, port, peer); err != nil {
		t.Fatal(err)
	}
	eventID = mustID(`INSERT INTO events(location_id,device_id,interface_id,event_type,severity,source,summary,occurred_at,resolved_at) VALUES($1,$2,$3,'link_down','warning','fixture','Fixture Event',now()-interval '60 days',now()) RETURNING id::text`, room, device, port)
	builtin := mustID(`INSERT INTO device_profiles(slug,category,vendor,model,rated_power_w) VALUES('backup-builtin','switch','Fixture','Builtin',120) RETURNING id::text`)
	builtinDevice := mustID(`INSERT INTO devices(room_id,profile_id,name) VALUES($1,$2,'Builtin Device') RETURNING id::text`, room, builtin)
	mustID(`INSERT INTO incidents(code,location_id,device_id,profile_id,related_event_id,title,severity,category,created_by,started_at) VALUES('BACKUP-INCIDENT',$1,$2,$3,$4::bigint,'Fixture Incident','p2','switch_hw','fixture',now()) RETURNING id::text`, room, device, profileID, eventID)
	if _, err := source.Pool.Exec(ctx, `INSERT INTO wiki_sync_pages(doc_key,section,title,content_hash,markdown,synced_by,manual_override) VALUES('backup-fixture','fixture','Fixture','hash','Manual fixture content','fixture',true)`); err != nil {
		t.Fatal(err)
	}
	plan := mustID(`INSERT INTO inspection_plans(code,month,random_seed,created_by) VALUES('BACKUP-PLAN','2026-12',42,'fixture') RETURNING id::text`)
	if _, err := source.Pool.Exec(ctx, `INSERT INTO inspection_plan_items(plan_id,location_id,site_name,selection_reason) VALUES($1,$2,'Fixture','random_sample')`, plan, room); err != nil {
		t.Fatal(err)
	}
	photo := []byte("fixture evidence bytes")
	if err := os.WriteFile(filepath.Join(source.BackupUploadDir, "fixture.png"), photo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Pool.Exec(ctx, `INSERT INTO attachments(file_name,content_type,size_bytes,storage_path,uploaded_by,location_id) VALUES('fixture.png','image/png',$1,'fixture.png','fixture',$2)`, len(photo), room); err != nil {
		t.Fatal(err)
	}

	var sourceName, targetName string
	if err := source.Pool.QueryRow(ctx, `SELECT current_database()`).Scan(&sourceName); err != nil {
		t.Fatal(err)
	}
	if err := target.Pool.QueryRow(ctx, `SELECT current_database()`).Scan(&targetName); err != nil {
		t.Fatal(err)
	}
	if sourceName == targetName {
		t.Fatal("source and target are the same actual database")
	}
	var rawProfile []byte
	if err := source.Pool.QueryRow(ctx, `SELECT to_jsonb(p) FROM device_profiles p WHERE id=$1`, profileID).Scan(&rawProfile); err != nil {
		t.Fatal(err)
	}
	var profile map[string]json.RawMessage
	if err := json.Unmarshal(rawProfile, &profile); err != nil {
		t.Fatal(err)
	}
	const targetProfileID = "11111111-1111-4111-8111-111111111111"
	profile["id"], _ = json.Marshal(targetProfileID)
	rawProfile, _ = json.Marshal(profile)
	if _, err := target.Pool.Exec(ctx, `INSERT INTO device_profiles SELECT * FROM json_populate_record(NULL::device_profiles,$1::json)`, string(rawProfile)); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Pool.Exec(ctx, `INSERT INTO events(id,event_type,severity,source,summary) VALUES($1::bigint,'link_down','warning','target','Unrelated target event')`, eventID); err != nil {
		t.Fatal(err)
	}
	// Both location and collector use distinct target IDs but the same stable keys.
	var targetRoom, targetCollector string
	if err := target.Pool.QueryRow(ctx, `INSERT INTO locations(type,code,name) VALUES('room','BACKUP-ROOM','Backup Fixture') RETURNING id::text`).Scan(&targetRoom); err != nil {
		t.Fatal(err)
	}
	if err := target.Pool.QueryRow(ctx, `INSERT INTO collectors(location_id,code,name,mode) VALUES($1,'BACKUP-COLLECTOR','Fixture','central') RETURNING id::text`, targetRoom).Scan(&targetCollector); err != nil {
		t.Fatal(err)
	}
	// Only synthetic credentials: neither export nor restore may transfer them.
	if _, err := source.Pool.Exec(ctx, `UPDATE collectors SET machine_token='synthetic-source-token',attrs='{"secret":"synthetic"}' WHERE id=$1`, collector); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Pool.Exec(ctx, `UPDATE collectors SET machine_token='synthetic-target-token' WHERE id=$1`, targetCollector); err != nil {
		t.Fatal(err)
	}
	var targetBuiltin string
	if err := target.Pool.QueryRow(ctx, `INSERT INTO device_profiles(slug,category,vendor,model,rated_power_w) VALUES('backup-builtin','switch','Fixture','Builtin',999) RETURNING id::text`).Scan(&targetBuiltin); err != nil {
		t.Fatal(err)
	}

	var retained int
	if err := source.Pool.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE related_event_id=$1::bigint`, eventID).Scan(&retained); err != nil || retained != 1 {
		t.Fatal("archive severed an incident reference")
	}
	original, err := source.ExportFullBackup(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	originalJSON, err := EncodeBackupJSON(original)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(originalJSON, []byte("synthetic-source-token")) {
		t.Fatal("collector credential leaked into backup")
	}
	if _, err := target.RestoreBackupBundle(ctx, originalJSON, "fixture"); err != nil {
		t.Fatal(err)
	}
	payload, err := source.BuildFullBackupZIPBytes(ctx, "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := target.RestoreBackupBundle(ctx, payload, "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	var correct bool
	if err := target.Pool.QueryRow(ctx, `SELECT d.profile_id=$1::uuid AND d.collector_id=$2::uuid AND r.max_load_kg=1777 AND p.rated_power_w=180
 FROM devices d JOIN racks r ON r.id=d.rack_id JOIN device_profiles p ON p.id=d.profile_id WHERE d.id=$3::uuid`, targetProfileID, targetCollector, device).Scan(&correct); err != nil || !correct {
		t.Fatal("restored device dependencies or rack weight differ")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT i.profile_id=$1::uuid AND e.id<>$2::bigint AND e.summary='Fixture Event' AND e.device_id=i.device_id FROM incidents i JOIN events e ON e.id=i.related_event_id WHERE i.code='BACKUP-INCIDENT'`, targetProfileID, eventID).Scan(&correct); err != nil || !correct {
		t.Fatal("restored incident references differ")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT manual_override AND markdown='Manual fixture content' FROM wiki_sync_pages WHERE doc_key='backup-fixture'`).Scan(&correct); err != nil || !correct {
		t.Fatal("manual Wiki override was lost")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT count(*)=1 FROM inspection_plan_items WHERE plan_id=$1`, plan).Scan(&correct); err != nil || !correct {
		t.Fatal("plan items were lost")
	}
	restored, err := os.ReadFile(filepath.Join(target.BackupUploadDir, "fixture.png"))
	if err != nil || !bytes.Equal(photo, restored) {
		t.Fatal("attachment bytes were not restored")
	}

	if err := target.Pool.QueryRow(ctx, `SELECT count(*)=2 AND count(*) FILTER(WHERE summary='Unrelated target event')=1 FROM events`).Scan(&correct); err != nil || !correct {
		t.Fatal("repeated restore changed or duplicated target events")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT machine_token='synthetic-target-token' FROM collectors WHERE id=$1`, targetCollector).Scan(&correct); err != nil || !correct {
		t.Fatal("target collector credential changed")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT d.profile_id=$1 AND p.rated_power_w=999 FROM devices d JOIN device_profiles p ON p.id=d.profile_id WHERE d.id=$2`, targetBuiltin, builtinDevice).Scan(&correct); err != nil || !correct {
		t.Fatal("builtin mapping changed target model")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT a.peer_interface_id=b.id AND b.peer_interface_id=a.id FROM interfaces a JOIN interfaces b ON b.id=$2 WHERE a.id=$1`, port, peer).Scan(&correct); err != nil || !correct {
		t.Fatal("interface peer links differ")
	}
	if err := target.Pool.QueryRow(ctx, `SELECT interface_id=$1 FROM events WHERE summary='Fixture Event'`, port).Scan(&correct); err != nil || !correct {
		t.Fatal("event interface reference differs")
	}

	var nextID int64
	if err := target.Pool.QueryRow(ctx, `INSERT INTO events(event_type,severity,source,summary) VALUES('link_up','info','target','Next event') RETURNING id`).Scan(&nextID); err != nil || nextID <= 2 {
		t.Fatal("event sequence did not advance")
	}
	after, err := source.ExportFullBackup(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if original.SHA256 != after.SHA256 {
		t.Fatal("source changed during restore")
	}
	// Also restore into a completely fresh migrated target: custom dependencies
	// must be created, not merely matched to a preloaded target profile.
	fresh := newBackupFixtureDatabase(t, admin, ctx)
	if _, err := fresh.RestoreBackupBundle(ctx, payload, "fixture"); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Pool.QueryRow(ctx, `SELECT p.source='custom' AND p.is_customized AND p.rated_power_w=180 AND c.code='BACKUP-COLLECTOR' AND e.summary='Fixture Event' FROM devices d JOIN device_profiles p ON p.id=d.profile_id JOIN collectors c ON c.id=d.collector_id JOIN incidents i ON i.device_id=d.id JOIN events e ON e.id=i.related_event_id WHERE d.id=$1`, device).Scan(&correct); err != nil || !correct {
		t.Fatal("fresh target did not create custom dependencies")
	}

	// A missing file or broken dependency must roll back both database and filesystem changes.
	broken, err := ParseBackupPayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	broken.Files = nil
	broken.SHA256 = backupChecksum(broken)
	raw, err := EncodeBackupJSON(broken)
	if err != nil {
		t.Fatal(err)
	}
	empty := newBackupFixtureDatabase(t, admin, ctx)
	if _, err := empty.RestoreBackupBundle(ctx, raw, "fixture"); err == nil {
		t.Fatal("accepted a backup without its attachment")
	}
	if err := empty.Pool.QueryRow(ctx, `SELECT count(*)=0 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("failed restore left database rows")
	}
	broken, err = ParseBackupPayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	_ = json.Unmarshal(broken.Tables["devices"], &rows)
	for _, row := range rows {
		if row["id"] == device {
			row["collector_id"] = "00000000-0000-0000-0000-000000000001"
		}
	}
	broken.Tables["devices"], _ = json.Marshal(rows)
	broken.SHA256 = backupChecksum(broken)
	raw, _ = EncodeBackupJSON(broken)
	if _, err := empty.RestoreBackupBundle(ctx, raw, "fixture"); err == nil {
		t.Fatal("accepted a missing collector dependency")
	}
	if err := empty.Pool.QueryRow(ctx, `SELECT count(*)=0 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("broken dependency left rows")
	}
	// A valid package reaching a deliberate late audit failure must roll back rows,
	// filesystem writes and transactional sequence advancement.
	rollback := newBackupFixtureDatabase(t, admin, ctx)
	if _, err := rollback.Pool.Exec(ctx, `CREATE FUNCTION fixture_reject_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic late restore failure'; END $$; CREATE TRIGGER fixture_reject_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fixture_reject_audit()`); err != nil {
		t.Fatal(err)
	}
	var beforeSequence, afterSequence int64
	if err := rollback.Pool.QueryRow(ctx, `SELECT last_value FROM events_id_seq`).Scan(&beforeSequence); err != nil {
		t.Fatal(err)
	}
	if _, err := rollback.RestoreBackupBundle(ctx, payload, "fixture"); err == nil {
		t.Fatal("late failure was accepted")
	}
	if err := rollback.Pool.QueryRow(ctx, `SELECT count(*)=0 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("late failure left rows")
	}
	if _, err := os.Stat(filepath.Join(rollback.BackupUploadDir, "fixture.png")); !os.IsNotExist(err) {
		t.Fatal("late failure left attachment file")
	}
	if err := rollback.Pool.QueryRow(ctx, `SELECT last_value FROM events_id_seq`).Scan(&afterSequence); err != nil || beforeSequence != afterSequence {
		t.Fatal("late failure changed sequence")
	}
	// Conflicting model identities are rejected without overwriting target data.
	conflict := newBackupFixtureDatabase(t, admin, ctx)
	if _, err := conflict.Pool.Exec(ctx, `INSERT INTO device_profiles(slug,category,vendor,model) VALUES('backup-fixture-profile','switch','Fixture','Conflicting model')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conflict.RestoreBackupBundle(ctx, payload, "fixture"); err == nil {
		t.Fatal("conflicting custom model accepted")
	}
	if err := conflict.Pool.QueryRow(ctx, `SELECT count(*)=0 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("model conflict wrote rows")
	}
	// A v2 package without collector/event identity cannot safely reuse IDs.
	legacy := *original
	legacy.SchemaVersion = "siteward-backup-v2"
	legacy.SHA256 = computeTablesChecksum(legacy.Tables)
	var legacyRaw []byte
	// Keep a readable v2 manifest using its original tables, then reject its unresolved references.
	legacy.Tables = map[string]json.RawMessage{}
	for _, name := range []string{"locations", "vendors", "racks", "devices", "interfaces", "incidents"} {
		legacy.Tables[name] = original.Tables[name]
	}
	legacy.SHA256 = computeTablesChecksum(legacy.Tables)
	legacyRaw, err = EncodeBackupJSON(&legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseBackupPayload(legacyRaw); err != nil {
		t.Fatal(err)
	}
	if _, err := target.RestoreBackupBundle(ctx, legacyRaw, "fixture"); err == nil {
		t.Fatal("legacy source-only collector/event IDs accepted")
	}

	idConflict := newBackupFixtureDatabase(t, admin, ctx)
	if _, err := idConflict.Pool.Exec(ctx, `INSERT INTO locations(id,type,code,name) VALUES($1,'room','UNRELATED','Unrelated')`, room); err != nil {
		t.Fatal(err)
	}
	if _, err := idConflict.RestoreBackupBundle(ctx, payload, "fixture"); err == nil {
		t.Fatal("target UUID collision accepted")
	}
	if err := idConflict.Pool.QueryRow(ctx, `SELECT count(*)=1 AND count(*) FILTER(WHERE code='UNRELATED')=1 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("UUID conflict changed target")
	}
	wrongOwner := newBackupFixtureDatabase(t, admin, ctx)
	var unrelatedRoom string
	if err := wrongOwner.Pool.QueryRow(ctx, `INSERT INTO locations(type,code,name) VALUES('room','UNRELATED','Unrelated') RETURNING id::text`).Scan(&unrelatedRoom); err != nil {
		t.Fatal(err)
	}
	if _, err := wrongOwner.Pool.Exec(ctx, `INSERT INTO collectors(location_id,code,name,mode) VALUES($1,'BACKUP-COLLECTOR','Fixture','central')`, unrelatedRoom); err != nil {
		t.Fatal(err)
	}
	if _, err := wrongOwner.RestoreBackupBundle(ctx, payload, "fixture"); err == nil {
		t.Fatal("collector code with wrong ownership accepted")
	}
	// Old manifests with a usable slug and no unprovable references remain restorable.
	safeLegacy := BackupBundle{SchemaVersion: "siteward-backup-v2", Tables: map[string]json.RawMessage{}}
	safeLegacy.Tables["locations"] = original.Tables["locations"]
	var legacyDevices []map[string]any
	if err := json.Unmarshal(original.Tables["devices"], &legacyDevices); err != nil {
		t.Fatal(err)
	}
	for _, row := range legacyDevices {
		if row["id"] == builtinDevice {
			safeLegacy.Tables["devices"], _ = json.Marshal([]map[string]any{row})
		}
	}
	safeLegacy.SHA256 = computeTablesChecksum(safeLegacy.Tables)
	safeRaw, err := EncodeBackupJSON(&safeLegacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.RestoreBackupBundle(ctx, safeRaw, "fixture"); err != nil {
		t.Fatalf("safe legacy restore rejected: %v", err)
	}

	missingEvent := *original
	missingEvent.Tables = map[string]json.RawMessage{}
	for name, raw := range original.Tables {
		missingEvent.Tables[name] = raw
	}
	missingEvent.Tables["events"] = json.RawMessage(`[]`)
	missingEvent.Counts = map[string]int{}
	for name, count := range original.Counts {
		missingEvent.Counts[name] = count
	}
	missingEvent.Counts["events"] = 0
	missingEvent.SHA256 = backupChecksum(&missingEvent)
	missingRaw, err := EncodeBackupJSON(&missingEvent)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.RestoreBackupBundle(ctx, missingRaw, "fixture"); err == nil || !strings.Contains(err.Error(), "incidents.related_event_id") {
		t.Fatal("missing event identity not rejected in preflight")
	}
	if err := empty.Pool.QueryRow(ctx, `SELECT count(*)=0 FROM locations`).Scan(&correct); err != nil || !correct {
		t.Fatal("missing event wrote rows")
	}

}

package store

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLegacyBackupChecksumOrder(t *testing.T) {
	// Literal hash from the original twenty-table order, independent of the
	// current export specification. Newly added dependencies cannot change it.
	bundle := &BackupBundle{SchemaVersion: "siteward-backup-v2", Tables: map[string]json.RawMessage{
		"locations": json.RawMessage(`[]`), "incidents": json.RawMessage(`[{"id":"fixture"}]`), "peripheral_printers": json.RawMessage(`[]`),
	}}
	const expected = "b46a2f3ddc62d88bc404bf8c481f3aecb0aad6bb96941e0999bbb3270b6fc2e9"
	if got := backupChecksum(bundle); got != expected {
		t.Fatalf("legacy checksum changed: %s", got)
	}
	raw, err := EncodeBackupJSON(bundle)
	if err != nil {
		t.Fatal(err)
	}
	bundle.SHA256 = expected
	raw, err = EncodeBackupJSON(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ParseBackupPayload(raw); err != nil {
		t.Fatal(err)
	}
}

func TestBackupDependencyExportWhitelist(t *testing.T) {
	for _, spec := range backupTablesSpec {
		if spec.name == "collectors" || spec.name == "device_profiles" || spec.name == "events" {
			if strings.Contains(spec.sql, "SELECT *") || strings.Contains(spec.sql, "machine_token") {
				t.Fatalf("unsafe dependency export: %s", spec.name)
			}
		}
	}
}

func TestBackupEventIdentityAndBigint(t *testing.T) {
	var rows []backupRow
	if err := decodeBackupRows([]byte(`[{"id":9007199254740993,"occurred_at":"2026-12-27T08:00:00+08:00","summary":"first"}]`), &rows); err != nil {
		t.Fatal(err)
	}
	if backupID(rows[0]["id"]) != "9007199254740993" {
		t.Fatal("bigint ID lost precision")
	}
	target := backupRow{"id": json.Number("2"), "occurred_at": "2026-12-27T00:00:00Z", "summary": "first"}
	if !backupCompatible("events", rows[0], target) {
		t.Fatal("same event with another ID/time zone not recognized")
	}
	target["summary"] = "unrelated"
	if backupCompatible("events", rows[0], target) {
		t.Fatal("unrelated event was reused")
	}
}

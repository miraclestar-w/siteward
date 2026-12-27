package store

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"testing"
)

func TestParseBackupPayloadValidationAndZIPExtraction(t *testing.T) {
	tables := map[string]json.RawMessage{
		"locations": json.RawMessage(`[]`),
		"vendors":   json.RawMessage(`[]`),
	}
	bundle := BackupBundle{
		SchemaVersion: "siteward-backup-v2",
		ExportedAt:    "2026-12-22T18:00:00+08:00",
		ExportedBy:    "admin",
		SHA256:        computeTablesChecksum(tables),
		Counts:        map[string]int{"locations": 0},
		Tables:        tables,
	}
	manifestBytes, _ := json.Marshal(bundle)

	// 1. Direct JSON parse succeeds
	parsed, err := ParseBackupPayload(manifestBytes)
	if err != nil {
		t.Fatalf("direct json parse failed: %v", err)
	}
	if parsed.ExportedBy != "admin" {
		t.Fatalf("unexpected exported_by: %s", parsed.ExportedBy)
	}

	// 2. ZIP wrapper containing backup_manifest.json succeeds
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("backup_manifest.json")
	_, _ = w.Write(manifestBytes)
	_ = zw.Close()

	parsedZip, err := ParseBackupPayload(zbuf.Bytes())
	if err != nil {
		t.Fatalf("zip backup parse failed: %v", err)
	}
	if parsedZip.SchemaVersion != "siteward-backup-v2" {
		t.Fatalf("unexpected schema: %s", parsedZip.SchemaVersion)
	}

	// 3. Tampered checksum MUST fail
	bundle.SHA256 = "000000tampered"
	badBytes, _ := json.Marshal(bundle)
	if _, err := ParseBackupPayload(badBytes); err == nil {
		t.Fatalf("expected checksum mismatch error on tampered backup")
	}
}

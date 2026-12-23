package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"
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

func TestLivePostgreSQLBackupAndRestoreRoundtrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pg := openLiveTestPG(t, ctx)
	defer pg.Close()

	// 1. Export JSON bundle
	bundle, err := pg.ExportFullBackup(ctx, "test-runner")
	if err != nil {
		t.Fatalf("ExportFullBackup failed: %v", err)
	}
	if bundle.Counts["locations"] == 0 || bundle.Counts["devices"] == 0 {
		t.Fatalf("expected non-empty locations and devices in backup, got %+v", bundle.Counts)
	}

	// 2. Build Full ZIP bundle (manifest + CSVs + Wiki MD)
	zipBytes, err := pg.BuildFullBackupZIPBytes(ctx, "test-runner", false)
	if err != nil {
		t.Fatalf("BuildFullBackupZIPBytes failed: %v", err)
	}

	// 3. Safe idempotent restore from ZIP bundle
	res, err := pg.RestoreBackupBundle(ctx, zipBytes, "test-runner")
	if err != nil {
		t.Fatalf("RestoreBackupBundle failed: %v", err)
	}
	if res.TotalApplied == 0 {
		t.Fatalf("expected >0 upserted rows during roundtrip restore, got 0")
	}
}

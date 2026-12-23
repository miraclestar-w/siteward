package store

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMaskWebhookURL(t *testing.T) {
	got := MaskWebhookURL("https://oapi.dingtalk.com/robot/send?access_token=supersecret12345")
	if got != "https://oapi.dingtalk.com/robot/send?***" {
		t.Fatalf("unexpected masked dingtalk url: %q", got)
	}
	feishu := MaskWebhookURL("https://open.feishu.cn/open-apis/bot/v2/hook/abcdef0123456789abcdef")
	if feishu != "https://open.feishu.cn/open-apis/bot/v2/...***" {
		t.Fatalf("unexpected masked feishu url: %q", feishu)
	}
	if MaskWebhookURL("not a url") != "***" {
		t.Fatalf("expected invalid url to mask as ***")
	}
}

func TestEncryptDecryptBackupAESGCM(t *testing.T) {
	plain := []byte(`{"version":"siteward-backup-v1","hello":"world"}`)
	if _, err := EncryptBackupAESGCM(plain, "short"); err == nil {
		t.Fatal("expected error for short passphrase")
	}
	enc, err := EncryptBackupAESGCM(plain, "SiteWardBackupKey2026!")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if !IsEncryptedBackup(enc) {
		t.Fatal("expected SWENC1 header")
	}
	if bytes.Equal(enc, plain) {
		t.Fatal("ciphertext should differ from plaintext")
	}
	if _, err := DecryptBackupAESGCM(enc, "WrongPassphrase123"); err == nil {
		t.Fatal("expected decrypt failure with wrong key")
	}
	dec, err := DecryptBackupAESGCM(enc, "SiteWardBackupKey2026!")
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("decrypted mismatch: got %q", string(dec))
	}
}

func TestComputeBackupHealthStatus(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	if d, st := ComputeBackupHealthStatus(nil, now); d != -1 || st != "never" {
		t.Fatalf("expected (-1, never), got (%d, %s)", d, st)
	}
	tsHealthy := now.Add(-48 * time.Hour)
	if d, st := ComputeBackupHealthStatus(&tsHealthy, now); d != 2 || st != "healthy" {
		t.Fatalf("expected (2, healthy), got (%d, %s)", d, st)
	}
	tsWarn := now.Add(-10 * 24 * time.Hour)
	if d, st := ComputeBackupHealthStatus(&tsWarn, now); d != 10 || st != "warning" {
		t.Fatalf("expected (10, warning), got (%d, %s)", d, st)
	}
	tsOverdue := now.Add(-20 * 24 * time.Hour)
	if d, st := ComputeBackupHealthStatus(&tsOverdue, now); d != 20 || st != "overdue" {
		t.Fatalf("expected (20, overdue), got (%d, %s)", d, st)
	}
}

func TestResolveSSORolePrecedence(t *testing.T) {
	mapping := map[string]string{
		"dept-ops":   "site_owner",
		"noc-audit":  "reviewer",
		"sec-admins": "admin",
	}
	role, matched := ResolveSSORole([]string{"dept-ops", "noc-audit"}, mapping, "viewer")
	if !matched || role != "reviewer" {
		t.Fatalf("expected reviewer with matched=true, got (%q, %v)", role, matched)
	}
	role, matched = ResolveSSORole([]string{"unknown-group"}, mapping, "site_owner")
	if matched || role != "site_owner" {
		t.Fatalf("expected default fallback site_owner with matched=false, got (%q, %v)", role, matched)
	}
	role, matched = ResolveSSORole([]string{"SEC-ADMINS"}, mapping, "viewer")
	if !matched || role != "admin" {
		t.Fatalf("expected case-insensitive admin match, got (%q, %v)", role, matched)
	}
}

func TestVerifyBackupPayloadDrill(t *testing.T) {
	tables := map[string]json.RawMessage{
		"locations": json.RawMessage(`[{"id":"1"},{"id":"2"}]`),
		"racks":     json.RawMessage(`[{"id":"r1"}]`),
	}
	bundle := BackupBundle{
		SchemaVersion: "siteward-backup-v2",
		ExportedAt:    "2026-05-20T12:00:00+08:00",
		ExportedBy:    "admin",
		SHA256:        computeTablesChecksum(tables),
		Tables:        tables,
	}
	rawJSON, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	res, err := VerifyBackupPayload(rawJSON, "", "test.json")
	if err != nil {
		t.Fatalf("plain verify failed: %v", err)
	}
	if !res.Verified || res.Encrypted || res.TotalRecords != 3 || res.TableCounts["locations"] != 2 {
		t.Fatalf("unexpected verify result: %+v", res)
	}

	// Encrypted SWENC1 round-trip drill
	enc, err := EncryptBackupAESGCM(rawJSON, "DrillPassphrase2026!")
	if err != nil {
		t.Fatal(err)
	}
	resEnc, err := VerifyBackupPayload(enc, "DrillPassphrase2026!", "test.zip.enc")
	if err != nil {
		t.Fatalf("encrypted verify failed: %v", err)
	}
	if !resEnc.Verified || !resEnc.Encrypted || resEnc.TotalRecords != 3 {
		t.Fatalf("unexpected encrypted verify result: %+v", resEnc)
	}

	// Tampered checksum must fail drill
	bundle.SHA256 = "0000badchecksum"
	badJSON, _ := json.Marshal(bundle)
	if _, err := VerifyBackupPayload(badJSON, "", "bad.json"); err == nil {
		t.Fatal("expected tampered checksum to fail verification")
	}
}

func TestBuildS3PutRequestSigV4(t *testing.T) {
	cfg := BackupS3Config{
		Endpoint:  "https://s3.example.com",
		Bucket:    "siteward-backups",
		Prefix:    "prod/dcim",
		Region:    "ap-east-1",
		AccessKey: "AKIAEXAMPLE123",
		SecretKey: "SuperSecretKeyExample456",
	}
	now := time.Date(2026, 5, 20, 8, 30, 0, 0, time.UTC)
	req, uri, err := BuildS3PutRequest(context.Background(), cfg, "backup-20260520.zip.enc", []byte("payload"), now)
	if err != nil {
		t.Fatalf("BuildS3PutRequest failed: %v", err)
	}
	if uri != "s3://siteward-backups/prod/dcim/backup-20260520.zip.enc" {
		t.Fatalf("unexpected uri: %s", uri)
	}
	auth := req.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE123/20260520/ap-east-1/s3/aws4_request") {
		t.Fatalf("unexpected Authorization header: %s", auth)
	}
	if req.Header.Get("X-Amz-Date") != "20260520T083000Z" {
		t.Fatalf("unexpected X-Amz-Date: %s", req.Header.Get("X-Amz-Date"))
	}
}

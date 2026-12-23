package store

import (
	"bytes"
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

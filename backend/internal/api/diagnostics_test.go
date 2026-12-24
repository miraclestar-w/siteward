package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanUploadDirectoryIdentifiesOrphansAndAge(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	writeFile := func(name, content string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatalf("chtimes %s: %v", name, err)
		}
	}

	writeFile("referenced.jpg", "12345", 48*time.Hour)
	writeFile("orphan_old.png", "1234567890", 30*time.Hour)
	writeFile("orphan_fresh.png", "1234", 2*time.Hour)
	writeFile(".hidden_keep", "secret", 48*time.Hour)
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	refs := map[string]bool{"referenced.jpg": true}
	diag, cands, err := scanUploadDirectory(dir, refs, now, 24*time.Hour)
	if err != nil {
		t.Fatalf("scanUploadDirectory error: %v", err)
	}
	if diag.TotalFiles != 3 {
		t.Fatalf("expected 3 total regular non-hidden files, got %d", diag.TotalFiles)
	}
	if diag.ReferencedFiles != 1 {
		t.Fatalf("expected 1 referenced file, got %d", diag.ReferencedFiles)
	}
	if diag.OrphanFiles != 2 || diag.OrphanBytes != 14 {
		t.Fatalf("expected 2 orphans (14 bytes), got %d (%d bytes)", diag.OrphanFiles, diag.OrphanBytes)
	}
	if diag.ReclaimableFiles != 1 || diag.ReclaimableBytes != 10 {
		t.Fatalf("expected 1 reclaimable orphan (10 bytes), got %d (%d bytes)", diag.ReclaimableFiles, diag.ReclaimableBytes)
	}
	if len(cands) != 1 || cands[0].Name != "orphan_old.png" {
		t.Fatalf("unexpected candidates: %+v", cands)
	}
}

func TestDedupeNonEmptyIDs(t *testing.T) {
	got := dedupeNonEmptyIDs([]string{" a ", "", "b", "a", "  ", "c", "d"}, 3)
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("unexpected deduped ids: %v", got)
	}
}

func TestAuthDiagnosticsHelpers(t *testing.T) {
	weak := NewAuthManager("short-dev-secret", "peer")
	if weak.SecretStrengthOK() {
		t.Fatalf("expected weak secret to report false")
	}
	strong := NewAuthManager("0123456789abcdef0123456789abcdef0123456789abcdef", "peer")
	if !strong.SecretStrengthOK() {
		t.Fatalf("expected strong secret to report true")
	}
	if strong.ActiveLockoutCount() != 0 {
		t.Fatalf("expected 0 locked accounts initially")
	}
	for i := 0; i < accountLockoutThreshold; i++ {
		strong.RecordFailedLogin("alice")
	}
	if strong.ActiveLockoutCount() != 1 {
		t.Fatalf("expected 1 locked account, got %d", strong.ActiveLockoutCount())
	}
	strong.ClearFailedLogins("alice")
	if strong.ActiveLockoutCount() != 0 {
		t.Fatalf("expected 0 locked accounts after unlock")
	}
}

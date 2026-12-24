package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

func TestBuildEvidenceBundleZIPAndManifest(t *testing.T) {
	csvBytes := encodeSafeCSVBytes([]string{"标题", "备注"}, [][]string{{"=cmd|' /C calc'!A0", "ok"}})
	if !strings.Contains(string(csvBytes), "'=cmd") {
		t.Fatalf("expected formula neutralization in CSV, got %q", string(csvBytes))
	}

	raw, err := buildEvidenceBundleZIP("2026-04", "admin", "global", []bundleFileEntry{
		{Name: "report.json", Data: []byte(`{"month":"2026-04"}`)},
		{Name: "rectifications.csv", Data: csvBytes},
	})
	if err != nil {
		t.Fatalf("buildEvidenceBundleZIP failed: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("invalid zip archive: %v", err)
	}

	contents := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", f.Name, err)
		}
		contents[f.Name] = b
	}

	manifest := string(contents["MANIFEST.sha256"])
	if manifest == "" {
		t.Fatal("missing MANIFEST.sha256")
	}
	for _, name := range []string{"report.json", "rectifications.csv"} {
		sum := sha256.Sum256(contents[name])
		expectedHex := hex.EncodeToString(sum[:])
		if !strings.Contains(manifest, expectedHex+"  "+name) {
			t.Fatalf("manifest missing valid sha256 for %s:\n%s", name, manifest)
		}
	}
}

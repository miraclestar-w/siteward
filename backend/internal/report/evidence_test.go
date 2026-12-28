package report

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"dcim/internal/domain"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestEvidenceBundleIntegrityAndSafeRendering(t *testing.T) {
	rep := &domain.MonthlyReport{Month: "2026-12", ScopeKey: "test-scope", GeneratedAt: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), RecentIncidents: []domain.Incident{{Title: "=formula", RootCause: "<script>synthetic</script>"}}}
	zero := 0.0
	rep.CompletedInspections = []domain.Inspection{
		{Code: "NA", Status: "completed", TotalCount: 1},
		{Code: "ZERO", Status: "completed", TotalCount: 1, FailCount: 1, ScorePct: &zero},
		{Code: "LEGACY", Status: "completed"},
	}
	rep.Markdown = RenderMonthlyReportMarkdown(rep)
	raw, err := BuildMonthlyEvidenceBundle(rep, "tester")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, entry := range reader.File {
		stream, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = data
	}
	if len(files) != 7 {
		t.Fatalf("file count=%d", len(files))
	}
	for _, name := range []string{"inspections.csv", "report.md", "report-print.html"} {
		for _, label := range []string{"无有效样本", "口径未知", "0.0%"} {
			if !bytes.Contains(files[name], []byte(label)) {
				t.Errorf("%s omitted %s", name, label)
			}
		}
	}
	manifest := string(files["MANIFEST.sha256"])
	for name, data := range files {
		if name == "MANIFEST.sha256" {
			continue
		}
		digest := sha256.Sum256(data)
		line := fmt.Sprintf("%s  %s  (%d bytes)", hex.EncodeToString(digest[:]), name, len(data))
		if !strings.Contains(manifest, line) {
			t.Fatalf("missing checksum: %s", name)
		}
	}
	if !bytes.Contains(files["incidents.csv"], []byte("'=formula")) || !bytes.HasPrefix(files["incidents.csv"], []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("CSV injection protection/BOM changed")
	}
	html := string(files["report-print.html"])
	if strings.Contains(html, "<script>synthetic</script>") || !strings.Contains(html, "&lt;script&gt;synthetic&lt;/script&gt;") {
		t.Fatal("print HTML did not escape incident text")
	}
}

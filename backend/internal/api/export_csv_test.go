package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteCSVDownloadFormulaInjectionAndBOM(t *testing.T) {
	rec := httptest.NewRecorder()
	writeCSVDownload(rec, "test.csv", []string{"Name", "Note"}, [][]string{
		{"=HYPERLINK(\"http://evil\")", "+1+1"},
		{"-2*3", "@SUM(A1:A2)"},
		{"Normal Device", "Safe text"},
	})

	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="test.csv"`) {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	raw := rec.Body.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM prefix")
	}
	text := string(raw[3:])
	for _, dangerous := range []string{`"'=HYPERLINK`, `'+1+1`, `'-2*3`, `'@SUM(A1:A2)`} {
		if !strings.Contains(text, dangerous) {
			t.Fatalf("expected formula-neutralized token %q in CSV:\n%s", dangerous, text)
		}
	}
	if !strings.Contains(text, "Normal Device,Safe text") {
		t.Fatalf("normal row corrupted in CSV:\n%s", text)
	}
}

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseDeviceImportCSVHeadersAndValidation(t *testing.T) {
	csvData := "\ufeff设备名称,机房编码,机柜编号,U位,型号Slug,管理IP,资产编号,序列号,状态,安装面\n" +
		"# comment row skipped\n" +
		"CORE-SW-01,SH-DC1,R01,42,cisco-c9300-48p,10.10.0.1,AST-1,SN-1,online,front\n" +
		",SH-DC1,R01,10,cisco-c9300-48p,10.10.0.2,AST-2,SN-2,online,front\n" +
		"BAD-U-01,SH-DC1,R01,99,cisco-c9300-48p,10.10.0.3,AST-3,SN-3,online,front\n" +
		"BAD-ST-01,SH-DC1,R01,12,cisco-c9300-48p,10.10.0.4,AST-4,SN-4,broken,front\n"

	rows, errs, err := parseDeviceImportCSV(csvData)
	if err != nil {
		t.Fatalf("unexpected fatal parse error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 valid parsed row, got %d", len(rows))
	}
	if rows[0].Name != "CORE-SW-01" || rows[0].RoomRef != "SH-DC1" || rows[0].RackRef != "R01" || rows[0].UPosition == nil || *rows[0].UPosition != 42 {
		t.Fatalf("unexpected parsed row: %+v", rows[0])
	}
	if len(errs) != 3 {
		t.Fatalf("expected 3 row validation errors, got %d: %+v", len(errs), errs)
	}
}

func TestCheckRackUOverlap(t *testing.T) {
	existing := []rackUSlot{{start: 10, end: 11, name: "SRV-A"}}
	if msg := checkRackUOverlap(existing, 11, 2, 42); msg == "" {
		t.Fatalf("expected overlap at U11..U12 with U10..U11")
	}
	if msg := checkRackUOverlap(existing, 12, 2, 42); msg != "" {
		t.Fatalf("expected U12..U13 not to overlap, got %s", msg)
	}
	if msg := checkRackUOverlap(existing, 42, 2, 42); msg == "" {
		t.Fatalf("expected out-of-bounds U42..U43 on 42U rack")
	}
}

func TestDeviceImportTemplateCSVDownload(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/devices/import-template.csv", nil)
	rec := httptest.NewRecorder()
	s.handleDeviceImportTemplateCSV(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "\ufeffname,room_code,rack_code,u_position,profile_slug") {
		t.Fatalf("unexpected template header: %q", body[:min(80, len(body))])
	}
}

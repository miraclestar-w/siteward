package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dcim/internal/domain"
	"dcim/internal/service"
)

func TestCircuitCSVRoundTripDoesNotPromoteImportTime(t *testing.T) {
	tested := time.Date(2024, 8, 16, 8, 12, 1, 123000000, time.UTC)
	imported := tested.AddDate(0, 2, 0)
	zero, short := 0.0, 0.025
	recorder := httptest.NewRecorder()
	writeCircuitCSV(recorder, []domain.Circuit{
		{LocationCode: "S", LocationName: "Room", Carrier: "第一,运营商", CircuitCode: "A", Role: "primary", BandwidthMbps: 500, Status: "degraded", LastFailoverSec: &zero, LastFailoverTested: &tested, LastFailoverImportedAt: &imported},
		{LocationCode: "S", CircuitCode: "B", Role: "backup", LastFailoverSec: &short, LastFailoverImportedAt: &imported},
		{LocationCode: "S", CircuitCode: "C", Role: "backup"},
	})
	csv := recorder.Body.String()
	if !strings.Contains(csv, "电路编号") || !strings.Contains(csv, imported.Format(time.RFC3339Nano)) {
		t.Fatalf("missing circuit header or import metadata: %s", csv)
	}
	rows, warnings := domain.ParseCircuitsCSV(csv)
	if len(warnings) != 0 || len(rows) != 3 {
		t.Fatalf("expected exactly three data rows: %+v %v", rows, warnings)
	}
	if r := rows[0]; r.LocationCode != "S" || r.Carrier != "第一,运营商" || r.Status != "degraded" || r.LastFailoverSec == nil || *r.LastFailoverSec != 0 || r.LastFailoverTested == nil || !r.LastFailoverTested.Equal(tested) {
		t.Fatalf("dated zero: %+v", r)
	}
	if r := rows[1]; r.LastFailoverSec == nil || *r.LastFailoverSec != short || r.LastFailoverTested != nil {
		t.Fatalf("undated short duration: %+v", r)
	}
	if r := rows[2]; r.LastFailoverSec != nil || r.LastFailoverTested != nil {
		t.Fatalf("missing duration: %+v", r)
	}
}

func TestCreateCircuitRejectsOrphanTestDate(t *testing.T) {
	fixture := &httpLedgerFixture{}
	server := &Server{ledger: service.NewGovernanceLedgerService(fixture, nil)}
	claims := &Claims{Role: "site_owner", SiteScopes: []string{"allowed"}}
	writer := httptest.NewRecorder()
	request := workflowRequest(http.MethodPost, "", `{"location_id":"allowed","last_failover_tested":"2025-01-01T00:00:00Z"}`, claims)
	server.handleCreateCircuit(writer, request)
	if writer.Code != http.StatusBadRequest || fixture.writes != 0 {
		t.Fatalf("accepted a test date without a measurement: status %d, writes %d", writer.Code, fixture.writes)
	}
}

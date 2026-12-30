package api

import (
	"bytes"
	"context"
	"dcim/internal/domain"
	"dcim/internal/service"
	"dcim/internal/store"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type httpLedgerFixture struct {
	service.GovernanceLedgerRepository
	writes, lists, imports int
	scope                  *domain.ScopeFilter
	rows                   []domain.CircuitImportRow
}

func (f *httpLedgerFixture) CreateCircuit(context.Context, *domain.Circuit) error {
	f.writes++
	return nil
}
func (f *httpLedgerFixture) CreateZone(context.Context, *domain.WorkplaceZone) error {
	f.writes++
	return nil
}
func (f *httpLedgerFixture) ListCircuits(_ context.Context, location string, scope *domain.ScopeFilter) ([]domain.Circuit, error) {
	f.lists++
	f.scope = scope
	return []domain.Circuit{}, nil
}
func (f *httpLedgerFixture) ListZones(_ context.Context, location string, scope *domain.ScopeFilter) ([]domain.WorkplaceZone, error) {
	f.lists++
	f.scope = scope
	return []domain.WorkplaceZone{}, nil
}
func (*httpLedgerFixture) ResolveRoomIDByCode(_ context.Context, code string) (string, error) {
	switch code {
	case "A":
		return "allowed", nil
	case "B":
		return "hidden", nil
	}
	return "", errors.New("no rows in result set")
}
func (f *httpLedgerFixture) ImportCircuitRows(_ context.Context, rows []domain.CircuitImportRow, warnings []string) (int, []string, error) {
	f.imports++
	f.rows = rows
	return len(rows), warnings, nil
}

func TestLedgerHTTPDeniesOutOfScopeReadsAndWrites(t *testing.T) {
	for _, handler := range []string{"circuit", "zone"} {
		t.Run(handler, func(t *testing.T) {
			fixture := &httpLedgerFixture{}
			server := &Server{ledger: service.NewGovernanceLedgerService(fixture, nil)}
			claims := &Claims{Username: "owner", Role: "site_owner", SiteScopes: []string{"allowed"}}
			read := httptest.NewRequest(http.MethodGet, "/api/v1/governance/fixture?location_id=hidden", nil)
			read = read.WithContext(context.WithValue(read.Context(), claimsCtxKey, claims))
			denied := httptest.NewRecorder()
			if handler == "circuit" {
				server.handleListCircuits(denied, read)
			} else {
				server.handleListZones(denied, read)
			}
			write := workflowRequest(http.MethodPost, "", `{"location_id":"hidden"}`, claims)
			writeDenied := httptest.NewRecorder()
			if handler == "circuit" {
				server.handleCreateCircuit(writeDenied, write)
			} else {
				server.handleCreateZone(writeDenied, write)
			}
			if denied.Code != http.StatusForbidden || writeDenied.Code != http.StatusForbidden || fixture.lists != 0 || fixture.writes != 0 {
				t.Fatalf("scope gate: %d/%d lists=%d writes=%d", denied.Code, writeDenied.Code, fixture.lists, fixture.writes)
			}
			allowed := httptest.NewRequest(http.MethodGet, "/api/v1/governance/fixture?location_id=allowed", nil)
			allowed = allowed.WithContext(context.WithValue(allowed.Context(), claimsCtxKey, claims))
			result := httptest.NewRecorder()
			if handler == "circuit" {
				server.handleListCircuits(result, allowed)
			} else {
				server.handleListZones(result, allowed)
			}
			if result.Code != http.StatusOK || fixture.lists != 1 || fixture.scope == nil || !fixture.scope.Restricted || !fixture.scope.AllowsLocation("allowed") || fixture.scope.AllowsLocation("hidden") {
				t.Fatalf("scope forwarding: %d %+v", result.Code, fixture.scope)
			}
		})
	}
}

func TestCSVAndExcelHTTPShareWholeBatchAuthorization(t *testing.T) {
	for _, role := range []string{"site_owner", "reviewer"} {
		t.Run(role, func(t *testing.T) {
			fixture := &httpLedgerFixture{}
			server := &Server{ledger: service.NewGovernanceLedgerService(fixture, nil)}
			claims := &Claims{Username: "actor", Role: role, SiteScopes: []string{"allowed"}}
			csvRequest := workflowRequest(http.MethodPost, "", `{"csv_text":"A,Carrier,LINE-A,primary\nB,Carrier,LINE-B,backup"}`, claims)
			csvDenied := httptest.NewRecorder()
			server.handleImportCircuitsCSV(csvDenied, csvRequest)
			if csvDenied.Code != http.StatusForbidden || fixture.imports != 0 || !strings.Contains(csvDenied.Body.String(), "导入数据包含非管辖职场: B") {
				t.Fatalf("CSV gate: %d %s", csvDenied.Code, csvDenied.Body.String())
			}
			raw, err := store.RenderExcelWorkbook([]store.ExcelSheetSpec{{Name: "专线台账", Headers: []string{"location_code", "carrier", "circuit_code", "role"}, Rows: [][]any{{"A", "Carrier", "LINE-A", "primary"}, {"B", "Carrier", "LINE-B", "backup"}}}})
			if err != nil {
				t.Fatal(err)
			}
			excelRequest := httptest.NewRequest(http.MethodPost, "/api/v1/governance/fixture", bytes.NewReader(raw))
			excelRequest = excelRequest.WithContext(context.WithValue(excelRequest.Context(), claimsCtxKey, claims))
			excelDenied := httptest.NewRecorder()
			server.handleImportCircuitsExcel(excelDenied, excelRequest)
			if excelDenied.Code != http.StatusForbidden || fixture.imports != 0 || !strings.Contains(excelDenied.Body.String(), "导入表格包含非管辖职场: B") {
				t.Fatalf("Excel gate: %d %s", excelDenied.Code, excelDenied.Body.String())
			}
			csvAllowed := httptest.NewRecorder()
			server.handleImportCircuitsCSV(csvAllowed, workflowRequest(http.MethodPost, "", `{"csv_text":"A,Carrier,LINE-A,primary"}`, claims))
			if csvAllowed.Code != http.StatusOK || fixture.imports != 1 || len(fixture.rows) != 1 || fixture.rows[0].CircuitCode != "LINE-A" {
				t.Fatalf("authorized CSV: %d %s", csvAllowed.Code, csvAllowed.Body.String())
			}
		})
	}
}

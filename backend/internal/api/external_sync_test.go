package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnconfiguredSyncDoesNotReportSuccess(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/governance/adapters/external-sync", strings.NewReader(`{"status":"success","records_ok":8}`))
	response := httptest.NewRecorder()
	server.handleTriggerExternalSync(response, request)
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("unconfigured sync returned %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), "no job or watermark was recorded") {
		t.Fatal("missing explicit no-sync result")
	}
}

package obs

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestInitLoggerJSONAndRequestID(t *testing.T) {
	var buf bytes.Buffer
	l := InitLogger(LogConfig{
		Env:    "production",
		Level:  "debug",
		NodeID: "node-prod-1",
		Writer: &buf,
	})
	if l == nil {
		t.Fatal("expected non-nil logger")
	}

	ctx := WithRequestID(context.Background(), "req-abc12345")
	LoggerFromContext(ctx).Info("test message", "component", "unit")

	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec); err != nil {
		t.Fatalf("expected valid json log record, got %q: %v", buf.String(), err)
	}
	if rec["msg"] != "test message" {
		t.Fatalf("unexpected msg: %v", rec["msg"])
	}
	if rec["node"] != "node-prod-1" {
		t.Fatalf("expected node=node-prod-1, got %v", rec["node"])
	}
	if rec["request_id"] != "req-abc12345" {
		t.Fatalf("expected request_id=req-abc12345, got %v", rec["request_id"])
	}
	if rec["component"] != "unit" {
		t.Fatalf("expected component=unit, got %v", rec["component"])
	}
}

func TestParseLevelAndRequestIDSanitizer(t *testing.T) {
	if ParseLevel("DEBUG") != slog.LevelDebug {
		t.Fatal("expected debug level")
	}
	if ParseLevel("warn") != slog.LevelWarn {
		t.Fatal("expected warn level")
	}
	if ParseLevel("error") != slog.LevelError {
		t.Fatal("expected error level")
	}
	if ParseLevel("unknown") != slog.LevelInfo {
		t.Fatal("expected info default level")
	}

	if got := SanitizeOrGenerateRequestID("trace-123456"); got != "trace-123456" {
		t.Fatalf("expected valid request id preserved, got %q", got)
	}
	if got := SanitizeOrGenerateRequestID("bad\nheader"); len(got) != 16 || strings.Contains(got, "\n") {
		t.Fatalf("expected invalid header replaced with 16-char hex id, got %q", got)
	}
}

func TestNormalizeRouteCardinality(t *testing.T) {
	cases := map[string]string{
		"/healthz":                    "/healthz",
		"/metrics":                    "/metrics",
		"/api/v1/governance/overview": "/api/v1/governance/overview",
		"/api/v1/governance/inspections/ins-001/items/item-99": "/api/v1/governance/inspections/:id/items/:id",
		"/api/v1/governance/rectifications/export":             "/api/v1/governance/rectifications/export",
		"/api/v1/devices/550e8400-e29b-41d4-a716-446655440000": "/api/v1/devices/:id",
		"/api/v1/events/12345/ack":                             "/api/v1/events/:id/ack",
		"/assets/index-abc123.js":                              "/static/*",
		"/uploads/evidence-1.jpg":                              "/uploads/:file",
		"/m/inspect/ins-demo-1":                                "/spa",
	}
	for raw, want := range cases {
		if got := NormalizeRoute(raw); got != want {
			t.Errorf("NormalizeRoute(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMetricsWritePrometheus(t *testing.T) {
	m := NewMetrics()
	m.ObserveHTTP("GET", "/api/v1/governance/overview", 200, 12*time.Millisecond)
	m.ObserveHTTP("GET", "/api/v1/governance/overview", 200, 180*time.Millisecond)
	m.ObserveHTTP("POST", "/api/v1/governance/inspections/:id/items/:id", 500, 1500*time.Millisecond)

	var buf bytes.Buffer
	m.WritePrometheus(&buf, RuntimeSnapshot{
		NodeID:                "dcim-node-1",
		IsLeader:              true,
		HasDBPool:             true,
		DBAcquiredConns:       2,
		DBIdleConns:           6,
		DBTotalConns:          8,
		DBMaxConns:            25,
		WSClients:             4,
		HasIngest:             true,
		IngestQueuedEvents:    3,
		IngestFlushedEvents:   120,
		IngestDedupedEvents:   15,
		IngestDroppedOverload: 0,
		IngestFlushedISP:      40,
		HasPoller:             true,
		PollerCyclesTotal:     10,
		PollerSamplesWritten:  500,
		PollerTrapsReceived:   2,
		PollerLastCycleMs:     85,
		PollerCooldownDevices: 1,
		HasScheduler:          true,
		SchedRectScans:        5,
		SchedRectEscalated:    1,
		SchedConfigBackups:    8,
		SchedConfigChanges:    2,
		SchedMaintenanceRuns:  3,
	})
	out := buf.String()

	required := []string{
		"# TYPE siteward_process_uptime_seconds gauge",
		"# TYPE siteward_http_requests_total counter",
		`siteward_http_requests_total{method="GET",route="/api/v1/governance/overview",status="200"} 2`,
		`siteward_http_requests_total{method="POST",route="/api/v1/governance/inspections/:id/items/:id",status="500"} 1`,
		`siteward_http_request_duration_seconds_bucket{route="/api/v1/governance/overview",le="0.025"} 1`,
		`siteward_http_request_duration_seconds_bucket{route="/api/v1/governance/overview",le="0.25"} 2`,
		`siteward_http_request_duration_seconds_count{route="/api/v1/governance/overview"} 2`,
		`siteward_cluster_is_leader{node="dcim-node-1"} 1`,
		`siteward_ws_connected_clients 4`,
		`siteward_db_pool_acquired_conns 2`,
		`siteward_ingest_flushed_events_total 120`,
		`siteward_poller_samples_written_total 500`,
		`siteward_scheduler_maintenance_runs_total 3`,
	}
	for _, needle := range required {
		if !strings.Contains(out, needle) {
			t.Errorf("prometheus output missing %q\nfull output:\n%s", needle, out)
		}
	}
}

package obs

import (
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultDurationBuckets are standard HTTP latency histogram buckets in seconds.
var DefaultDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// RuntimeSnapshot holds point-in-time operational stats pulled from live SiteWard subsystems on each /metrics scrape.
type RuntimeSnapshot struct {
	NodeID   string
	IsLeader bool

	HasDBPool       bool
	DBAcquiredConns int32
	DBIdleConns     int32
	DBTotalConns    int32
	DBMaxConns      int32

	WSClients int

	HasIngest             bool
	IngestQueuedEvents    int
	IngestFlushedEvents   int64
	IngestDedupedEvents   int64
	IngestDroppedOverload int64
	IngestFlushedISP      int64

	HasPoller             bool
	PollerCyclesTotal     int64
	PollerSamplesWritten  int64
	PollerTrapsReceived   int64
	PollerLastCycleMs     int64
	PollerCooldownDevices int

	HasScheduler         bool
	SchedRectScans       int64
	SchedRectEscalated   int64
	SchedConfigBackups   int64
	SchedConfigChanges   int64
	SchedMaintenanceRuns int64
}

type httpReqKey struct {
	Method string
	Route  string
	Status string
}

type histData struct {
	buckets []uint64 // len == len(DefaultDurationBuckets)
	count   uint64
	sum     float64
}

// Metrics collects HTTP server metrics and renders Prometheus exposition format (0.0.4).
type Metrics struct {
	startedAt time.Time
	inFlight  atomic.Int64

	mu              sync.RWMutex
	reqCount        map[httpReqKey]uint64
	reqHist         map[string]*histData // keyed by normalized route
	authOutcome     map[string]uint64    // success, invalid_credentials, rate_limited, sso_success, sso_error
	authRateLimited uint64
}

func NewMetrics() *Metrics {
	return &Metrics{
		startedAt:   time.Now(),
		reqCount:    make(map[httpReqKey]uint64),
		reqHist:     make(map[string]*histData),
		authOutcome: make(map[string]uint64),
	}
}

// RecordAuthAttempt records a login or SSO authentication attempt outcome.
func (m *Metrics) RecordAuthAttempt(outcome string) {
	if m == nil {
		return
	}
	if outcome == "" {
		outcome = "other"
	}
	m.mu.Lock()
	m.authOutcome[outcome]++
	if outcome == "rate_limited" {
		m.authRateLimited++
	}
	m.mu.Unlock()
}

func (m *Metrics) IncInFlight() { m.inFlight.Add(1) }
func (m *Metrics) DecInFlight() { m.inFlight.Add(-1) }

// ObserveHTTP records a completed HTTP request with bounded route cardinality.
func (m *Metrics) ObserveHTTP(method, route string, status int, dur time.Duration) {
	if m == nil {
		return
	}
	if method == "" {
		method = http.MethodGet
	}
	if route == "" {
		route = "/other"
	}
	statusClass := strconv.Itoa(status)
	sec := dur.Seconds()
	if sec < 0 {
		sec = 0
	}

	m.mu.Lock()
	k := httpReqKey{Method: method, Route: route, Status: statusClass}
	m.reqCount[k]++

	h := m.reqHist[route]
	if h == nil {
		h = &histData{buckets: make([]uint64, len(DefaultDurationBuckets))}
		m.reqHist[route] = h
	}
	h.count++
	h.sum += sec
	for i, bound := range DefaultDurationBuckets {
		if sec <= bound {
			h.buckets[i]++
		}
	}
	m.mu.Unlock()
}

// NormalizeRoute collapses dynamic path parameters into ":id" so Prometheus labels never explode in cardinality.
func NormalizeRoute(path string) string {
	if path == "" || path == "/" {
		return "/"
	}
	if strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/catalog/assets/") {
		return "/static/*"
	}
	if strings.HasPrefix(path, "/uploads/") {
		return "/uploads/:file"
	}
	if !strings.HasPrefix(path, "/api/") && path != "/healthz" && path != "/metrics" {
		// SPA frontend routes
		return "/spa"
	}

	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	out := make([]string, len(parts))
	for i, seg := range parts {
		if i > 0 && isDynamicIDSegment(parts[i-1], seg) {
			out[i] = ":id"
		} else {
			out[i] = seg
		}
	}
	return "/" + strings.Join(out, "/")
}

var idParentSegments = map[string]bool{
	"devices":        true,
	"racks":          true,
	"rooms":          true,
	"locations":      true,
	"sites":          true,
	"events":         true,
	"users":          true,
	"vendors":        true,
	"circuits":       true,
	"inspections":    true,
	"items":          true,
	"templates":      true,
	"rectifications": true,
	"incidents":      true,
	"articles":       true,
	"snapshots":      true,
	"backups":        true,
	"profiles":       true,
	"plans":          true,
	"attachments":    true,
}

func isDynamicIDSegment(prev, seg string) bool {
	if seg == "" {
		return false
	}
	if idParentSegments[prev] {
		// Keep known static sub-actions intact
		switch seg {
		case "export", "import", "summary", "stats", "overview", "batch", "test", "sync", "generate", "latest", "upload", "bulk", "health", "categories", "tree", "search":
			return false
		default:
			return true
		}
	}
	// Pure numeric or UUID-like tokens anywhere in /api/
	if isAllDigits(seg) || isUUIDLike(seg) {
		return true
	}
	return false
}

func isAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isUUIDLike(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func escapePromLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

// WritePrometheus writes all collected metrics in Prometheus text exposition format 0.0.4.
func (m *Metrics) WritePrometheus(w io.Writer, snap RuntimeSnapshot) {
	var b strings.Builder

	// Process & Go runtime
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	uptime := time.Since(m.startedAt).Seconds()

	b.WriteString("# HELP siteward_process_uptime_seconds Process uptime in seconds.\n")
	b.WriteString("# TYPE siteward_process_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "siteward_process_uptime_seconds %.3f\n", uptime)

	b.WriteString("# HELP siteward_go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE siteward_go_goroutines gauge\n")
	fmt.Fprintf(&b, "siteward_go_goroutines %d\n", runtime.NumGoroutine())

	b.WriteString("# HELP siteward_go_mem_alloc_bytes Number of bytes allocated and still in use.\n")
	b.WriteString("# TYPE siteward_go_mem_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "siteward_go_mem_alloc_bytes %d\n", mem.Alloc)

	b.WriteString("# HELP siteward_go_mem_sys_bytes Number of bytes obtained from system.\n")
	b.WriteString("# TYPE siteward_go_mem_sys_bytes gauge\n")
	fmt.Fprintf(&b, "siteward_go_mem_sys_bytes %d\n", mem.Sys)

	b.WriteString("# HELP siteward_go_gc_cycles_total Total number of completed GC cycles.\n")
	b.WriteString("# TYPE siteward_go_gc_cycles_total counter\n")
	fmt.Fprintf(&b, "siteward_go_gc_cycles_total %d\n", mem.NumGC)

	// HTTP metrics
	b.WriteString("# HELP siteward_http_requests_in_flight Current number of in-flight HTTP requests.\n")
	b.WriteString("# TYPE siteward_http_requests_in_flight gauge\n")
	fmt.Fprintf(&b, "siteward_http_requests_in_flight %d\n", m.inFlight.Load())

	m.mu.RLock()
	reqKeys := make([]httpReqKey, 0, len(m.reqCount))
	for k := range m.reqCount {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].Route != reqKeys[j].Route {
			return reqKeys[i].Route < reqKeys[j].Route
		}
		if reqKeys[i].Method != reqKeys[j].Method {
			return reqKeys[i].Method < reqKeys[j].Method
		}
		return reqKeys[i].Status < reqKeys[j].Status
	})

	b.WriteString("# HELP siteward_http_requests_total Total number of HTTP requests processed.\n")
	b.WriteString("# TYPE siteward_http_requests_total counter\n")
	for _, k := range reqKeys {
		fmt.Fprintf(&b, "siteward_http_requests_total{method=\"%s\",route=\"%s\",status=\"%s\"} %d\n",
			escapePromLabel(k.Method), escapePromLabel(k.Route), escapePromLabel(k.Status), m.reqCount[k])
	}

	routes := make([]string, 0, len(m.reqHist))
	for r := range m.reqHist {
		routes = append(routes, r)
	}
	sort.Strings(routes)

	b.WriteString("# HELP siteward_http_request_duration_seconds HTTP request latency distribution in seconds.\n")
	b.WriteString("# TYPE siteward_http_request_duration_seconds histogram\n")
	for _, r := range routes {
		h := m.reqHist[r]
		escRoute := escapePromLabel(r)
		for i, bound := range DefaultDurationBuckets {
			fmt.Fprintf(&b, "siteward_http_request_duration_seconds_bucket{route=\"%s\",le=\"%s\"} %d\n",
				escRoute, strconv.FormatFloat(bound, 'f', -1, 64), h.buckets[i])
		}
		fmt.Fprintf(&b, "siteward_http_request_duration_seconds_bucket{route=\"%s\",le=\"+Inf\"} %d\n", escRoute, h.count)
		fmt.Fprintf(&b, "siteward_http_request_duration_seconds_sum{route=\"%s\"} %.6f\n", escRoute, h.sum)
		fmt.Fprintf(&b, "siteward_http_request_duration_seconds_count{route=\"%s\"} %d\n", escRoute, h.count)
	}
	m.mu.RUnlock()

	// Cluster HA
	leaderVal := 0
	if snap.IsLeader {
		leaderVal = 1
	}
	b.WriteString("# HELP siteward_cluster_is_leader Whether this node currently holds the HA leader lease (1=leader, 0=follower).\n")
	b.WriteString("# TYPE siteward_cluster_is_leader gauge\n")
	fmt.Fprintf(&b, "siteward_cluster_is_leader{node=\"%s\"} %d\n", escapePromLabel(snap.NodeID), leaderVal)

	// WebSocket hub
	b.WriteString("# HELP siteward_ws_connected_clients Current active WebSocket client connections.\n")
	b.WriteString("# TYPE siteward_ws_connected_clients gauge\n")
	fmt.Fprintf(&b, "siteward_ws_connected_clients %d\n", snap.WSClients)

	// PostgreSQL pool
	if snap.HasDBPool {
		b.WriteString("# HELP siteward_db_pool_acquired_conns Currently acquired PostgreSQL pool connections.\n")
		b.WriteString("# TYPE siteward_db_pool_acquired_conns gauge\n")
		fmt.Fprintf(&b, "siteward_db_pool_acquired_conns %d\n", snap.DBAcquiredConns)

		b.WriteString("# HELP siteward_db_pool_idle_conns Currently idle PostgreSQL pool connections.\n")
		b.WriteString("# TYPE siteward_db_pool_idle_conns gauge\n")
		fmt.Fprintf(&b, "siteward_db_pool_idle_conns %d\n", snap.DBIdleConns)

		b.WriteString("# HELP siteward_db_pool_total_conns Total open PostgreSQL pool connections.\n")
		b.WriteString("# TYPE siteward_db_pool_total_conns gauge\n")
		fmt.Fprintf(&b, "siteward_db_pool_total_conns %d\n", snap.DBTotalConns)

		b.WriteString("# HELP siteward_db_pool_max_conns Configured maximum PostgreSQL pool connections.\n")
		b.WriteString("# TYPE siteward_db_pool_max_conns gauge\n")
		fmt.Fprintf(&b, "siteward_db_pool_max_conns %d\n", snap.DBMaxConns)
	}

	// Batch ingestor
	if snap.HasIngest {
		b.WriteString("# HELP siteward_ingest_queued_events Events currently buffered in memory awaiting batch flush.\n")
		b.WriteString("# TYPE siteward_ingest_queued_events gauge\n")
		fmt.Fprintf(&b, "siteward_ingest_queued_events %d\n", snap.IngestQueuedEvents)

		b.WriteString("# HELP siteward_ingest_flushed_events_total Total events flushed to PostgreSQL via batch ingestor.\n")
		b.WriteString("# TYPE siteward_ingest_flushed_events_total counter\n")
		fmt.Fprintf(&b, "siteward_ingest_flushed_events_total %d\n", snap.IngestFlushedEvents)

		b.WriteString("# HELP siteward_ingest_deduped_events_total Total duplicate events collapsed inside batch windows.\n")
		b.WriteString("# TYPE siteward_ingest_deduped_events_total counter\n")
		fmt.Fprintf(&b, "siteward_ingest_deduped_events_total %d\n", snap.IngestDedupedEvents)

		b.WriteString("# HELP siteward_ingest_dropped_events_total Total events dropped due to ingest queue overload.\n")
		b.WriteString("# TYPE siteward_ingest_dropped_events_total counter\n")
		fmt.Fprintf(&b, "siteward_ingest_dropped_events_total %d\n", snap.IngestDroppedOverload)

		b.WriteString("# HELP siteward_ingest_flushed_isp_total Total ISP probe summaries flushed via batch ingestor.\n")
		b.WriteString("# TYPE siteward_ingest_flushed_isp_total counter\n")
		fmt.Fprintf(&b, "siteward_ingest_flushed_isp_total %d\n", snap.IngestFlushedISP)
	}

	// Poller
	if snap.HasPoller {
		b.WriteString("# HELP siteward_poller_cycles_total Total hardware polling cycles completed.\n")
		b.WriteString("# TYPE siteward_poller_cycles_total counter\n")
		fmt.Fprintf(&b, "siteward_poller_cycles_total %d\n", snap.PollerCyclesTotal)

		b.WriteString("# HELP siteward_poller_samples_written_total Total telemetry samples written by built-in poller.\n")
		b.WriteString("# TYPE siteward_poller_samples_written_total counter\n")
		fmt.Fprintf(&b, "siteward_poller_samples_written_total %d\n", snap.PollerSamplesWritten)

		b.WriteString("# HELP siteward_poller_traps_received_total Total SNMP traps received by built-in listener.\n")
		b.WriteString("# TYPE siteward_poller_traps_received_total counter\n")
		fmt.Fprintf(&b, "siteward_poller_traps_received_total %d\n", snap.PollerTrapsReceived)

		b.WriteString("# HELP siteward_poller_last_cycle_ms Duration of the most recent polling cycle in milliseconds.\n")
		b.WriteString("# TYPE siteward_poller_last_cycle_ms gauge\n")
		fmt.Fprintf(&b, "siteward_poller_last_cycle_ms %d\n", snap.PollerLastCycleMs)

		b.WriteString("# HELP siteward_poller_cooldown_devices Devices currently in backoff cooldown.\n")
		b.WriteString("# TYPE siteward_poller_cooldown_devices gauge\n")
		fmt.Fprintf(&b, "siteward_poller_cooldown_devices %d\n", snap.PollerCooldownDevices)
	}

	// Scheduler
	if snap.HasScheduler {
		b.WriteString("# HELP siteward_scheduler_rect_scans_total Total overdue rectification scan runs.\n")
		b.WriteString("# TYPE siteward_scheduler_rect_scans_total counter\n")
		fmt.Fprintf(&b, "siteward_scheduler_rect_scans_total %d\n", snap.SchedRectScans)

		b.WriteString("# HELP siteward_scheduler_rect_escalated_total Total overdue rectifications escalated.\n")
		b.WriteString("# TYPE siteward_scheduler_rect_escalated_total counter\n")
		fmt.Fprintf(&b, "siteward_scheduler_rect_escalated_total %d\n", snap.SchedRectEscalated)

		b.WriteString("# HELP siteward_scheduler_config_backups_total Total scheduled read-only config backups executed.\n")
		b.WriteString("# TYPE siteward_scheduler_config_backups_total counter\n")
		fmt.Fprintf(&b, "siteward_scheduler_config_backups_total %d\n", snap.SchedConfigBackups)

		b.WriteString("# HELP siteward_scheduler_config_changes_total Total device configuration changes detected.\n")
		b.WriteString("# TYPE siteward_scheduler_config_changes_total counter\n")
		fmt.Fprintf(&b, "siteward_scheduler_config_changes_total %d\n", snap.SchedConfigChanges)

		b.WriteString("# HELP siteward_scheduler_maintenance_runs_total Total periodic PostgreSQL maintenance runs.\n")
		b.WriteString("# TYPE siteward_scheduler_maintenance_runs_total counter\n")
		fmt.Fprintf(&b, "siteward_scheduler_maintenance_runs_total %d\n", snap.SchedMaintenanceRuns)
	}

	// Auth security metrics
	m.mu.RLock()
	authRateLimited := m.authRateLimited
	authOutcomes := make([]string, 0, len(m.authOutcome))
	authCounts := make(map[string]uint64, len(m.authOutcome))
	for k, v := range m.authOutcome {
		authOutcomes = append(authOutcomes, k)
		authCounts[k] = v
	}
	m.mu.RUnlock()
	sort.Strings(authOutcomes)

	b.WriteString("# HELP siteward_auth_rate_limited_total Total login attempts rejected by brute-force rate limiting.\n")
	b.WriteString("# TYPE siteward_auth_rate_limited_total counter\n")
	fmt.Fprintf(&b, "siteward_auth_rate_limited_total %d\n", authRateLimited)

	if len(authOutcomes) > 0 {
		b.WriteString("# HELP siteward_auth_login_total Total authentication attempts by outcome.\n")
		b.WriteString("# TYPE siteward_auth_login_total counter\n")
		for _, oc := range authOutcomes {
			fmt.Fprintf(&b, "siteward_auth_login_total{outcome=%q} %d\n", oc, authCounts[oc])
		}
	}

	_, _ = io.WriteString(w, b.String())
}

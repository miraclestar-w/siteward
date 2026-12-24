package api

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"dcim/internal/obs"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	return n, err
}

// Hijack preserves WebSocket upgrades through the observability middleware.
func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer does not support hijacking")
	}
	return hj.Hijack()
}

// Flush preserves streaming responses through the observability middleware.
func (r *statusRecorder) Flush() {
	if fl, ok := r.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

// Unwrap supports http.ResponseController.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) collectRuntimeSnapshot() obs.RuntimeSnapshot {
	snap := obs.RuntimeSnapshot{}
	if s.cluster != nil {
		snap.NodeID = s.cluster.NodeID()
		snap.IsLeader = s.cluster.IsLeader()
	}
	if s.wsHub != nil {
		snap.WSClients = s.wsHub.ClientCount()
	}
	if s.pg != nil && s.pg.Pool != nil {
		st := s.pg.Pool.Stat()
		snap.HasDBPool = true
		snap.DBAcquiredConns = st.AcquiredConns()
		snap.DBIdleConns = st.IdleConns()
		snap.DBTotalConns = st.TotalConns()
		snap.DBMaxConns = st.MaxConns()
	}
	if s.batch != nil {
		bs := s.batch.Stats()
		snap.HasIngest = true
		snap.IngestQueuedEvents = bs.QueuedEvents
		snap.IngestFlushedEvents = bs.FlushedEvents
		snap.IngestDedupedEvents = bs.DedupedInBatch
		snap.IngestDroppedOverload = bs.DroppedOverload
		snap.IngestFlushedISP = bs.FlushedISP
	}
	if s.collector != nil {
		cs := s.collector.Stats()
		snap.HasPoller = true
		snap.PollerCyclesTotal = cs.CyclesTotal
		snap.PollerSamplesWritten = cs.SamplesWritten
		snap.PollerTrapsReceived = cs.TrapsReceived
		snap.PollerLastCycleMs = cs.LastCycleMs
		snap.PollerCooldownDevices = cs.CooldownDevices
	}
	if s.sched != nil {
		ss := s.sched.Stats()
		snap.HasScheduler = true
		snap.SchedRectScans = ss.RectScansTotal
		snap.SchedRectEscalated = ss.RectEscalatedTotal
		snap.SchedConfigBackups = ss.ConfigBackupsTotal
		snap.SchedConfigChanges = ss.ConfigChangesDetected
		snap.SchedMaintenanceRuns = ss.MaintenanceRunsTotal
	}
	return snap
}

func (s *Server) authorizeMetricsRequest(r *http.Request) bool {
	if s.metricsToken == "" {
		return true
	}
	// 1. Dedicated METRICS_TOKEN via Authorization: Bearer <token>
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(authz, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
		if len(tok) == len(s.metricsToken) && subtle.ConstantTimeCompare([]byte(tok), []byte(s.metricsToken)) == 1 {
			return true
		}
	}
	// 2. Internal cluster peer secret
	if s.auth != nil && len(s.auth.peerSecret) > 0 {
		got := []byte(r.Header.Get("X-Cluster-Secret"))
		if subtle.ConstantTimeCompare(got, s.auth.peerSecret) == 1 {
			return true
		}
	}
	// 3. Authenticated admin user session / JWT / admin API token
	if s.auth != nil {
		if tokenStr := extractBearerOrCookie(r); tokenStr != "" {
			if claims, err := s.auth.AuthenticateToken(r.Context(), tokenStr); err == nil && claims != nil && claims.Role == "admin" {
				return true
			}
		}
	}
	return false
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeMetricsRequest(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="siteward-metrics"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "metrics authentication required"})
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	s.metrics.WritePrometheus(w, s.collectRuntimeSnapshot())
}

func (s *Server) observeAndServe(w http.ResponseWriter, r *http.Request, next http.Handler) {
	reqID := obs.SanitizeOrGenerateRequestID(r.Header.Get("X-Request-ID"))
	w.Header().Set("X-Request-ID", reqID)
	r = r.WithContext(obs.WithRequestID(r.Context(), reqID))

	// Skip in-flight/duration metrics for long-lived WebSocket upgrade requests
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.URL.Path == "/api/v1/ws" {
		next.ServeHTTP(w, r)
		return
	}

	start := time.Now()
	s.metrics.IncInFlight()
	rec := &statusRecorder{ResponseWriter: w}
	next.ServeHTTP(rec, r)
	s.metrics.DecInFlight()

	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	dur := time.Since(start)
	route := obs.NormalizeRoute(r.URL.Path)
	s.metrics.ObserveHTTP(r.Method, route, status, dur)

	attrs := []any{
		"component", "http",
		"request_id", reqID,
		"method", r.Method,
		"path", r.URL.Path,
		"route", route,
		"status", status,
		"bytes", rec.bytes,
		"duration_ms", float64(dur.Microseconds()) / 1000.0,
		"remote_addr", r.RemoteAddr,
	}
	switch {
	case status >= 500:
		slog.Error("http request failed", attrs...)
	case status >= 400:
		slog.Warn("http request client error", attrs...)
	case r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.URL.Path == "/metrics" || route == "/static/*":
		slog.Debug("http request completed", attrs...)
	default:
		slog.Info("http request completed", attrs...)
	}
}

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/service"
	"dcim/internal/store"
	"errors"
)

func (s *Server) registerIngestAndScaleRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	opAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner", "operator"}, h)
	}
	govWrite := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner"}, h)
	}
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin"}, h)
	}

	s.mux.HandleFunc("POST /api/v1/ingest/prometheus", s.handlePrometheusIngest)
	s.mux.HandleFunc("POST /api/v1/governance/adapters/telemetry-batch", s.handleTelemetryBatchIngest)
	s.mux.HandleFunc("POST /api/v1/devices/{id}/collect-config", opAuth(s.handleCollectDeviceConfig))
	s.mux.HandleFunc("GET /api/v1/system/telemetry-runtime", anyAuth(s.handleTelemetryRuntime))
	s.mux.HandleFunc("GET /api/v1/system/backup/export.xlsx", adminAuth(s.handleExportExcel))
	s.mux.HandleFunc("POST /api/v1/governance/adapters/excel-import", govWrite(s.handleImportCircuitsExcel))
}

func (s *Server) authenticateCollectorOrRoles(w http.ResponseWriter, r *http.Request, roles []string) (authedByCollector bool, collectorLocID string, claims *Claims, ok bool) {
	ctx := r.Context()
	if tok := strings.TrimSpace(r.Header.Get("X-Collector-Token")); tok != "" {
		if _, locID, valid := s.pg.VerifyCollectorToken(ctx, tok); valid {
			return true, locID, nil, true
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid collector token"})
		return false, "", nil, false
	}
	tok := extractBearerOrCookie(r)
	if tok == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "collector token or user auth required"})
		return false, "", nil, false
	}
	parsed, err := s.auth.ParseToken(tok)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid auth token"})
		return false, "", nil, false
	}
	for _, allow := range roles {
		if parsed.Role == allow {
			return false, "", parsed, true
		}
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
	return false, "", nil, false
}

// handlePrometheusIngest receives Prometheus text exposition lines (from built-in pollers or edge agents)
// and writes them into the configured metrics backend (embedded tstorage TSDB or external VictoriaMetrics).
func (s *Server) handlePrometheusIngest(w http.ResponseWriter, r *http.Request) {
	_, _, _, ok := s.authenticateCollectorOrRoles(w, r, []string{"admin"})
	if !ok {
		return
	}
	if !s.telemetryEnabled || s.vm == nil || !s.vm.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "telemetry store disabled"})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read body failed"})
		return
	}
	if err := s.vm.ImportPrometheus(r.Context(), string(raw)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "ingested", "bytes": len(raw)})
}

// handleTelemetryBatchIngest buffers bulk events and ISP minute stats through BatchIngestor to protect PostgreSQL.
func (s *Server) handleTelemetryBatchIngest(w http.ResponseWriter, r *http.Request) {
	authedByCollector, collectorLoc, claims, ok := s.authenticateCollectorOrRoles(w, r, []string{"admin", "reviewer", "site_owner"})
	if !ok {
		return
	}
	if s.batch == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "batch ingestor unavailable"})
		return
	}
	var body struct {
		Events []struct {
			LocationID  string         `json:"location_id"`
			DeviceID    string         `json:"device_id"`
			DeviceName  string         `json:"device_name"`
			InterfaceID string         `json:"interface_id"`
			IfName      string         `json:"if_name"`
			EventType   string         `json:"event_type"`
			Severity    string         `json:"severity"`
			Source      string         `json:"source"`
			Summary     string         `json:"summary"`
			Detail      domain.JSONMap `json:"detail"`
			DedupKey    string         `json:"dedup_key"`
		} `json:"events"`
		ISPSummaries []struct {
			LocationID string  `json:"location_id"`
			CircuitID  *string `json:"circuit_id"`
			Target     string  `json:"target"`
			AvgMs      float64 `json:"avg_ms"`
			MaxMs      float64 `json:"max_ms"`
			JitterMs   float64 `json:"jitter_ms"`
			LossPct    float64 `json:"loss_pct"`
			RawSamples []any   `json:"raw_samples"`
		} `json:"isp_summaries"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ctx := r.Context()
	queuedEv, queuedISP := 0, 0
	for _, e := range body.Events {
		locID := strings.TrimSpace(e.LocationID)
		if authedByCollector && collectorLoc != "" {
			if locID == "" {
				locID = collectorLoc
			} else if locID != collectorLoc {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "collector scope mismatch"})
				return
			}
		}
		if !authedByCollector {
			if _, restricted := s.resolveAllowedRooms(ctx, claims); restricted {
				if locID == "" || !s.canAccessRoom(ctx, claims, locID) {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden room scope"})
					return
				}
			}
		}
		sev := e.Severity
		if sev != "critical" && sev != "warning" && sev != "info" {
			sev = "info"
		}
		ev := &domain.Event{
			OccurredAt: time.Now(),
			DeviceName: e.DeviceName,
			IfName:     e.IfName,
			EventType:  e.EventType,
			Severity:   sev,
			Source:     e.Source,
			Summary:    e.Summary,
			Detail:     e.Detail,
			DedupKey:   e.DedupKey,
		}
		if locID != "" {
			l := locID
			ev.LocationID = &l
		}
		if strings.TrimSpace(e.DeviceID) != "" {
			d := strings.TrimSpace(e.DeviceID)
			ev.DeviceID = &d
		}
		if strings.TrimSpace(e.InterfaceID) != "" {
			i := strings.TrimSpace(e.InterfaceID)
			ev.InterfaceID = &i
		}
		if s.batch.EnqueueEvent(ev) {
			queuedEv++
		}
	}
	for _, m := range body.ISPSummaries {
		ispLoc := strings.TrimSpace(m.LocationID)
		if authedByCollector && collectorLoc != "" {
			if ispLoc == "" {
				ispLoc = collectorLoc
			} else if ispLoc != collectorLoc {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "collector scope mismatch"})
				return
			}
		}
		if !authedByCollector && !s.canAccessRoom(ctx, claims, ispLoc) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden room scope"})
			return
		}
		if s.batch.EnqueueISP(ispLoc, m.CircuitID, m.Target, time.Now(), m.AvgMs, m.MaxMs, m.JitterMs, m.LossPct, m.RawSamples) {
			queuedISP++
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"queued_events": queuedEv, "queued_isp": queuedISP})
}

// handleCollectDeviceConfig performs an on-demand, strictly read-only SSH configuration inspection
// (built-in Oxidized replacement) and stores a masked snapshot only if config text changed.
func (s *Server) handleCollectDeviceConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	dev, err := s.pg.GetDeviceDetail(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if !s.canAccessRoom(ctx, claims, dev.RoomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权操作非管辖机房设备"})
		return
	}
	var body struct {
		SSHUser     string `json:"ssh_user"`
		SSHPassword string `json:"ssh_password"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	rawProto, _ := s.pg.GetDeviceProtocolConfigRaw(ctx, id)
	devTarget := *dev
	if len(rawProto) > 0 {
		devTarget.ProtocolCfg = rawProto
	}

	sshUser := strings.TrimSpace(body.SSHUser)
	sshPass := body.SSHPassword
	if sshUser == "" && devTarget.ProtocolCfg != nil {
		if u, ok := devTarget.ProtocolCfg["ssh_user"].(string); ok {
			sshUser = u
		}
		if p, ok := devTarget.ProtocolCfg["ssh_password"].(string); ok && sshPass == "" {
			sshPass = p
		}
	}
	if sshUser == "" {
		sshUser = strings.TrimSpace(os.Getenv("DEVICE_SSH_USER"))
	}
	if sshPass == "" {
		sshPass = os.Getenv("DEVICE_SSH_PASS")
	}

	if s.fetchReadOnlyConfig == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "read-only config capture unavailable"})
		return
	}
	snap, changed, err := s.fetchReadOnlyConfig(ctx, devTarget, sshUser, sshPass)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	actor := "system"
	if claims != nil {
		actor = claims.Username
	}
	s.pg.RecordAudit(ctx, actor, "collect_config_readonly", "device", id, map[string]any{"changed": changed, "version_ref": snap.VersionRef})
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": snap, "changed": changed})
}

func (s *Server) handleTelemetryRuntime(w http.ResponseWriter, r *http.Request) {
	tsdbMode := "disabled"
	if s.telemetryEnabled && s.vm != nil && s.vm.Enabled() {
		if s.vm.IsEmbedded() {
			tsdbMode = "embedded_tstorage"
		} else {
			tsdbMode = "external_vm"
		}
	}
	pubsubMode := "disabled"
	if s.bus != nil {
		if s.bus.IsEmbedded() {
			pubsubMode = "local_bus"
		} else {
			pubsubMode = "external_nats"
		}
	}
	var pollerStats *domain.CollectorStats
	if s.collector != nil {
		st := s.collector.Stats()
		pollerStats = &st
	}
	var batchStats *store.BatchIngestStats
	if s.batch != nil {
		st := s.batch.Stats()
		batchStats = &st
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"telemetry_enabled":   s.telemetryEnabled,
		"tsdb_mode":           tsdbMode,
		"tsdb_series_count":   s.vm.SeriesCount(),
		"tsdb_disk_bytes":     s.vm.DiskUsageBytes(),
		"tsdb_retention_days": s.vm.RetentionDays(),
		"pubsub_mode":         pubsubMode,
		"poller":              pollerStats,
		"batch_ingestor":      batchStats,
		"served_by":           s.cluster.NodeID(),
	})
}

func (s *Server) handleExportExcel(w http.ResponseWriter, r *http.Request) {
	raw, err := s.pg.BuildFullExcelWorkbook(r.Context())
	if err != nil {
		writeInternalError(w, "excel.export", err)
		return
	}
	fn := "siteward-workbook-" + time.Now().Format("20060102-1504") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fn+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleImportCircuitsExcel(w http.ResponseWriter, r *http.Request) {
	const maxExcelSize = 16 << 20 // 16 MiB hard body limit
	r.Body = http.MaxBytesReader(w, r.Body, maxExcelSize)
	ctx := r.Context()
	claims := ClaimsFromContext(ctx)
	var rawXLSX []byte
	var err error
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		if parseErr := r.ParseMultipartForm(maxExcelSize); parseErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or oversized multipart form"})
			return
		}
		file, _, openErr := r.FormFile("file")
		if openErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing file field"})
			return
		}
		defer file.Close()
		rawXLSX, err = io.ReadAll(io.LimitReader(file, 15<<20))
	} else {
		rawXLSX, err = io.ReadAll(io.LimitReader(r.Body, 15<<20))
	}
	if err != nil || len(rawXLSX) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "empty xlsx file"})
		return
	}

	parsed, errs := store.ParseCircuitsExcel(rawXLSX)

	_, restricted := s.resolveAllowedRooms(ctx, claims)
	applied, warnings, err := s.ledger.ImportRows(ctx, parsed, errs, service.CircuitImportPolicy{Restricted: restricted, Authorize: func(room string) bool { return s.canAccessRoom(ctx, claims, room) }, ForbiddenPrefix: "导入表格包含非管辖职场: "})
	if err != nil {
		var scopeError *service.LedgerScopeError
		if errors.As(err, &scopeError) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "excel.import", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
)

func (s *Server) registerEnhancementRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	govWrite := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner"}, h)
	}
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin"}, h)
	}

	// User self-service notification phone & profile
	s.mux.HandleFunc("PATCH /api/v1/auth/profile", anyAuth(s.handleUpdateProfile))

	// Global DingTalk alert rules + test push
	s.mux.HandleFunc("GET /api/v1/system/alert-config", anyAuth(s.handleGetAlertConfig))
	s.mux.HandleFunc("PUT /api/v1/system/alert-config", adminAuth(s.handleSaveAlertConfig))
	s.mux.HandleFunc("POST /api/v1/system/alert-config/test", adminAuth(s.handleTestDingTalk))

	// Event maintenance windows & monthly archival
	s.mux.HandleFunc("GET /api/v1/maintenance-windows", anyAuth(s.handleListMaintenance))
	s.mux.HandleFunc("POST /api/v1/maintenance-windows", govWrite(s.handleCreateMaintenance))
	s.mux.HandleFunc("DELETE /api/v1/maintenance-windows/{id}", govWrite(s.handleDeleteMaintenance))
	s.mux.HandleFunc("POST /api/v1/system/events/archive", adminAuth(s.handleArchiveEvents))

	// ISP on_anomaly minute summaries, 95th peak billing, monthly durations, & external sync watermarks
	s.mux.HandleFunc("GET /api/v1/governance/isp-summaries", anyAuth(s.handleListISPSummaries))
	s.mux.HandleFunc("POST /api/v1/governance/isp-summaries", govWrite(s.handleIngestISPMinute))
	s.mux.HandleFunc("GET /api/v1/governance/peak95", anyAuth(s.handleListPeak95))
	s.mux.HandleFunc("GET /api/v1/governance/monthly-durations", anyAuth(s.handleMonthlyDurations))
	s.mux.HandleFunc("GET /api/v1/governance/sync-jobs", anyAuth(s.handleListSyncJobs))
	s.mux.HandleFunc("POST /api/v1/governance/adapters/external-sync", govWrite(s.handleTriggerExternalSync))

	// Physical Cables, Patch Panels, A/B Power Redundancy Audit, & Printers
	s.mux.HandleFunc("GET /api/v1/cables", anyAuth(s.handleListCables))
	s.mux.HandleFunc("POST /api/v1/cables", govWrite(s.handleCreateCable))
	s.mux.HandleFunc("POST /api/v1/cables/{id}/verify", govWrite(s.handleVerifyCable))
	s.mux.HandleFunc("GET /api/v1/patch-ports", anyAuth(s.handleListPatchPorts))
	s.mux.HandleFunc("POST /api/v1/patch-ports/import", govWrite(s.handleImportPatchPortsCSV))
	s.mux.HandleFunc("GET /api/v1/power-redundancy", anyAuth(s.handleAuditPowerRedundancy))
	s.mux.HandleFunc("GET /api/v1/governance/printers", anyAuth(s.handleListPrinters))
	s.mux.HandleFunc("POST /api/v1/governance/printers", govWrite(s.handleCreatePrinter))

	// NAT-safe Edge Oxidized Config Push Endpoint
	s.mux.HandleFunc("POST /api/v1/edge/config-push", govWrite(s.handleEdgeConfigPush))
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	var body struct {
		DisplayName string `json:"display_name"`
		NotifyPhone string `json:"notify_phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateUserProfile(r.Context(), c.UserID, body.DisplayName, body.NotifyPhone); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleGetAlertConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.pg.GetAlertRulesConfig(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSaveAlertConfig(w http.ResponseWriter, r *http.Request) {
	var cfg domain.AlertRulesConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cfg.UpdatedBy = ClaimsFromContext(r.Context()).Username
	if err := s.pg.SaveAlertRulesConfig(r.Context(), &cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleTestDingTalk(w http.ResponseWriter, r *http.Request) {
	if err := s.pg.SendDingTalkTest(r.Context(), "SiteWard 测试通知", "这是一条来自 SiteWard 设施治理平台的钉钉连通性测试消息。"); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func (s *Server) handleListMaintenance(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListMaintenanceWindows(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateMaintenance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocationID *string `json:"location_id"`
		DeviceID   *string `json:"device_id"`
		Title      string  `json:"title"`
		Hours      int     `json:"hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if body.Hours <= 0 {
		body.Hours = 2
	}
	mw := &domain.MaintenanceWindow{
		LocationID: body.LocationID,
		DeviceID:   body.DeviceID,
		Title:      body.Title,
		StartAt:    time.Now(),
		EndAt:      time.Now().Add(time.Duration(body.Hours) * time.Hour),
		CreatedBy:  ClaimsFromContext(r.Context()).Username,
	}
	if err := s.pg.CreateMaintenanceWindow(r.Context(), mw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, mw)
}

func (s *Server) handleDeleteMaintenance(w http.ResponseWriter, r *http.Request) {
	if err := s.pg.DeleteMaintenanceWindow(r.Context(), r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleArchiveEvents(w http.ResponseWriter, r *http.Request) {
	days := 30
	if d, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && d > 0 {
		days = d
	}
	moved, err := s.pg.ArchiveOldResolvedEvents(r.Context(), days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"archived_count": moved})
}

func (s *Server) handleListISPSummaries(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListISPMinuteSummaries(r.Context(), 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleIngestISPMinute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LocationID   string  `json:"location_id"`
		LocationCode string  `json:"location_code"`
		CircuitID    *string `json:"circuit_id"`
		Target       string  `json:"target"`
		AvgLatencyMs float64 `json:"avg_latency_ms"`
		MaxLatencyMs float64 `json:"max_latency_ms"`
		JitterStdMs  float64 `json:"jitter_std_ms"`
		LossPct      float64 `json:"loss_pct"`
		RawSamples   []any   `json:"raw_samples"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	locID := body.LocationID
	if locID == "" && body.LocationCode != "" {
		resolved, err := s.pg.ResolveRoomIDByCode(r.Context(), body.LocationCode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown location_code"})
			return
		}
		locID = resolved
	}
	item, err := s.pg.IngestISPMinute(r.Context(), locID, body.CircuitID, body.Target, time.Now(), body.AvgLatencyMs, body.MaxLatencyMs, body.JitterStdMs, body.LossPct, body.RawSamples)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleListPeak95(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListCircuitPeak95(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleMonthlyDurations(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.GetMonthlyDurationStats(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListSyncJobs(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListSyncJobRuns(r.Context(), 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleTriggerExternalSync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source        string `json:"source"`
		JobKey        string `json:"job_key"`
		Status        string `json:"status"`
		RecordsOK     int    `json:"records_ok"`
		RecordsFailed int    `json:"records_failed"`
		Message       string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if body.JobKey == "" {
		body.JobKey = body.Source + "_sync"
	}
	if body.Status == "" {
		if body.RecordsFailed > 0 && body.RecordsOK > 0 {
			body.Status = "partial"
		} else if body.RecordsFailed > 0 {
			body.Status = "failed"
		} else {
			body.Status = "success"
		}
	}
	run, err := s.pg.RecordSyncJobRun(r.Context(), body.JobKey, body.Source, body.Status, body.RecordsOK, body.RecordsFailed, body.Message)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) handleListCables(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListCables(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCable(w http.ResponseWriter, r *http.Request) {
	var c domain.Cable
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.CreateCable(r.Context(), &c); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleVerifyCable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Verified bool `json:"verified"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := s.pg.VerifyCable(r.Context(), r.PathValue("id"), body.Verified); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleListPatchPorts(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListPatchPorts(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleImportPatchPortsCSV(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CSVText string `json:"csv_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.CSVText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_text is required"})
		return
	}
	applied, warnings, err := s.pg.ImportPatchPortsCSV(r.Context(), body.CSVText)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

func (s *Server) handleAuditPowerRedundancy(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.AuditPowerRedundancy(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListPrinters(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListPrinters(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreatePrinter(w http.ResponseWriter, r *http.Request) {
	var p domain.PeripheralPrinter
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.CreatePrinter(r.Context(), &p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleEdgeConfigPush(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceID    string `json:"device_id"`
		Source      string `json:"source"`
		Content     string `json:"content"`
		DiffSummary string `json:"diff_summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DeviceID == "" || strings.TrimSpace(body.Content) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device_id and content are required"})
		return
	}
	sum := sha256.Sum256([]byte(body.Content))
	snap := &domain.ConfigSnapshot{
		DeviceID:    body.DeviceID,
		VersionRef:  "edge-" + time.Now().Format("20060102150405"),
		Source:      body.Source,
		Checksum:    hex.EncodeToString(sum[:8]),
		Content:     body.Content,
		DiffSummary: body.DiffSummary,
	}
	if snap.Source == "" {
		snap.Source = "edge_oxidized"
	}
	if err := s.pg.InsertConfigSnapshot(r.Context(), *snap); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

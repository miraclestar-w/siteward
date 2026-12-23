package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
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

	// Global DingTalk/WeCom/Feishu alert rules + test push + delivery audit/retry (STRICTLY admin-only)
	s.mux.HandleFunc("GET /api/v1/system/alert-config", adminAuth(s.handleGetAlertConfig))
	s.mux.HandleFunc("PUT /api/v1/system/alert-config", adminAuth(s.handleSaveAlertConfig))
	s.mux.HandleFunc("POST /api/v1/system/alert-config/test", adminAuth(s.handleTestDingTalk))
	s.mux.HandleFunc("GET /api/v1/system/notification-deliveries", adminAuth(s.handleListNotificationDeliveries))
	s.mux.HandleFunc("POST /api/v1/system/notification-deliveries/{id}/retry", adminAuth(s.handleRetryNotificationDelivery))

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

	// NAT-safe Edge Oxidized Config Push Endpoint (accepts collector X-Collector-Token OR authenticated govWrite)
	s.mux.HandleFunc("POST /api/v1/edge/config-push", s.handleEdgeConfigPush)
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
	var body struct {
		Channel string `json:"channel"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	rep, err := s.pg.DispatchAlertNotificationByActor(
		r.Context(),
		"SiteWard 通道连通性测试",
		"这是一条来自 **SiteWard 设施治理平台** 的多通道连通性测试消息（支持钉钉 / 企业微信 / 飞书分级督办）。",
		"warning",
		body.Channel,
		actor,
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "report": rep})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "report": rep})
}

func (s *Server) handleListNotificationDeliveries(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	items, err := s.pg.ListNotificationDeliveries(r.Context(), limit)
	if err != nil {
		writeInternalError(w, "notifications.list_deliveries", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRetryNotificationDelivery(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing delivery id"})
		return
	}
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	updated, err := s.pg.RetryNotificationDelivery(r.Context(), id, actor)
	if err != nil {
		if updated == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "notification delivery record not found"})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "delivery": updated})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "delivery": updated})
}

func (s *Server) handleListMaintenance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.pg.ListMaintenanceWindows(ctx, scope)
	if err != nil {
		writeInternalError(w, "maintenance.list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateMaintenance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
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
	// Enforce room scope for restricted roles (site_owner cannot create global or cross-room maintenance windows)
	_, restricted := s.resolveAllowedRooms(ctx, c)
	if restricted {
		targetRoom := ""
		if body.LocationID != nil && strings.TrimSpace(*body.LocationID) != "" {
			targetRoom = strings.TrimSpace(*body.LocationID)
		} else if body.DeviceID != nil && strings.TrimSpace(*body.DeviceID) != "" {
			if rid, err := s.pg.GetDeviceRoomID(ctx, strings.TrimSpace(*body.DeviceID)); err == nil {
				targetRoom = rid
			}
		}
		if targetRoom == "" || !s.canAccessRoom(ctx, c, targetRoom) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权创建全局或非管辖机房维护窗口"})
			return
		}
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
		CreatedBy:  c.Username,
	}
	if err := s.pg.CreateMaintenanceWindow(ctx, mw); err != nil {
		writeInternalError(w, "maintenance.create", err)
		return
	}
	writeJSON(w, http.StatusCreated, mw)
}

func (s *Server) handleDeleteMaintenance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	id := r.PathValue("id")
	if _, restricted := s.resolveAllowedRooms(ctx, c); restricted {
		roomID, err := s.pg.GetMaintenanceWindowRoomID(ctx, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "maintenance window not found"})
			return
		}
		if roomID == "" || !s.canAccessRoom(ctx, c, roomID) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权删除全局或非管辖机房维护窗口"})
			return
		}
	}
	if err := s.pg.DeleteMaintenanceWindow(ctx, id); err != nil {
		writeInternalError(w, "maintenance.delete", err)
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
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListISPMinuteSummaries(r.Context(), 50, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleIngestISPMinute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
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
	locID := strings.TrimSpace(body.LocationID)
	if locID == "" && body.LocationCode != "" {
		resolved, err := s.pg.ResolveRoomIDByCode(ctx, body.LocationCode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown location_code"})
			return
		}
		locID = resolved
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权向非管辖机房写入专线监测数据"})
		return
	}
	item, err := s.pg.IngestISPMinute(ctx, locID, body.CircuitID, body.Target, time.Now(), body.AvgLatencyMs, body.MaxLatencyMs, body.JitterStdMs, body.LossPct, body.RawSamples)
	if err != nil {
		writeInternalError(w, "isp.ingest", err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleListPeak95(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListCircuitPeak95(r.Context(), r.URL.Query().Get("month"), scope)
	if err != nil {
		writeInternalError(w, "peak95.list", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleMonthlyDurations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.pg.GetMonthlyDurationStats(ctx, r.URL.Query().Get("month"), scope)
	if err != nil {
		writeInternalError(w, "monthly_durations.list", err)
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
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListCables(r.Context(), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCable(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cClaim := ClaimsFromContext(ctx)
	var c domain.Cable
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if roomID, err := s.pg.GetDeviceRoomID(ctx, c.ADeviceID); err != nil || !s.canAccessRoom(ctx, cClaim, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权操作该机房线缆"})
		return
	}
	if strings.TrimSpace(c.BDeviceID) != "" {
		if roomB, err := s.pg.GetDeviceRoomID(ctx, c.BDeviceID); err != nil || !s.canAccessRoom(ctx, cClaim, roomB) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权跨机房连接非管辖对端设备"})
			return
		}
	}
	if err := s.pg.CreateCable(ctx, &c); err != nil {
		writeInternalError(w, "cable.create", err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleVerifyCable(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cClaim := ClaimsFromContext(ctx)
	if roomID, err := s.pg.GetCableLocationID(ctx, r.PathValue("id")); err != nil || !s.canAccessRoom(ctx, cClaim, roomID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权核对非管辖机房线缆"})
		return
	}
	var body struct {
		Verified bool `json:"verified"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := s.pg.VerifyCable(ctx, r.PathValue("id"), body.Verified); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleListPatchPorts(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListPatchPorts(r.Context(), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleImportPatchPortsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	var body struct {
		CSVText string `json:"csv_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.CSVText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "csv_text is required"})
		return
	}
	applied, warnings, err := s.pg.ImportPatchPortsCSV(ctx, body.CSVText, scope)
	if err != nil {
		if errors.Is(err, store.ErrScopeForbidden) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "patch_ports.import", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

func (s *Server) handleAuditPowerRedundancy(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.AuditPowerRedundancy(r.Context(), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListPrinters(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListPrinters(r.Context(), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreatePrinter(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cClaim := ClaimsFromContext(ctx)
	var p domain.PeripheralPrinter
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, cClaim, p.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在该机房创建外设记录"})
		return
	}
	if err := s.pg.CreatePrinter(ctx, &p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleEdgeConfigPush(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	collectorTok := strings.TrimSpace(r.Header.Get("X-Collector-Token"))
	var machineColLoc string
	authedByCollector := false
	if collectorTok != "" {
		if _, locID, ok := s.pg.VerifyCollectorToken(ctx, collectorTok); ok {
			authedByCollector = true
			machineColLoc = locID
		} else {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid collector token"})
			return
		}
	}

	var claims *Claims
	if !authedByCollector {
		tok := extractBearerOrCookie(r)
		if tok == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "collector token or user auth required"})
			return
		}
		var err error
		claims, err = s.auth.ParseToken(tok)
		if err != nil || (claims.Role != "admin" && claims.Role != "reviewer" && claims.Role != "site_owner") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
	}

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
	devRoom, err := s.pg.GetDeviceRoomID(ctx, body.DeviceID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "device not found"})
		return
	}
	if authedByCollector && machineColLoc != "" && devRoom != machineColLoc {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "collector token cannot push config for another room"})
		return
	}
	if !authedByCollector && !s.canAccessRoom(ctx, claims, devRoom) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: device out of user scope"})
		return
	}

	maskedContent := store.MaskConfigSecrets(body.Content)
	sum := sha256.Sum256([]byte(maskedContent))
	snap := &domain.ConfigSnapshot{
		DeviceID:    body.DeviceID,
		VersionRef:  "edge-" + time.Now().Format("20060102150405"),
		Source:      body.Source,
		Checksum:    hex.EncodeToString(sum[:8]),
		Content:     maskedContent,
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

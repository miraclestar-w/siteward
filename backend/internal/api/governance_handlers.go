package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dcim/internal/domain"
	"dcim/internal/profile"
	"dcim/internal/store"
)

var allowedAttachmentExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".heic": "image/heic",
	".heif": "image/heic",
	".pdf":  "application/pdf",
}

func sniffSafeAttachmentType(head []byte, origExt string) (safeExt, safeMIME string, ok bool) {
	extLow := strings.ToLower(strings.TrimSpace(origExt))
	expectedMIME, extOK := allowedAttachmentExts[extLow]
	if !extOK {
		return "", "", false
	}
	detected := http.DetectContentType(head)
	switch {
	case detected == "image/jpeg" && (extLow == ".jpg" || extLow == ".jpeg"):
		return ".jpg", "image/jpeg", true
	case detected == "image/png" && extLow == ".png":
		return ".png", "image/png", true
	case detected == "image/webp" && extLow == ".webp":
		return ".webp", "image/webp", true
	case detected == "application/pdf" && extLow == ".pdf":
		return ".pdf", "application/pdf", true
	case (extLow == ".heic" || extLow == ".heif") && len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		brand := string(head[8:12])
		if brand == "heic" || brand == "heix" || brand == "mif1" || brand == "msf1" {
			return extLow, expectedMIME, true
		}
	}
	return "", "", false
}

func (s *Server) registerGovernanceRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	govWrite := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner"}, h)
	}
	reviewAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer"}, h)
	}
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin"}, h)
	}
	rectSubmitAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner", "vendor"}, h)
	}

	s.mux.HandleFunc("GET /api/v1/governance/overview", anyAuth(s.handleGovOverview))
	s.mux.HandleFunc("GET /api/v1/governance/vendors", anyAuth(s.handleListVendors))
	s.mux.HandleFunc("POST /api/v1/governance/vendors", reviewAuth(s.handleCreateVendor))
	s.mux.HandleFunc("GET /api/v1/governance/circuits", anyAuth(s.handleListCircuits))
	s.mux.HandleFunc("POST /api/v1/governance/circuits", govWrite(s.handleCreateCircuit))
	s.mux.HandleFunc("GET /api/v1/governance/zones", anyAuth(s.handleListZones))
	s.mux.HandleFunc("POST /api/v1/governance/zones", govWrite(s.handleCreateZone))

	s.mux.HandleFunc("POST /api/v1/governance/adapters/circuits-import", govWrite(s.handleImportCircuitsCSV))
	s.mux.HandleFunc("POST /api/v1/governance/adapters/external-incident", govWrite(s.handleIngestExternalIncident))

	s.mux.HandleFunc("GET /api/v1/governance/checklists", anyAuth(s.handleListChecklists))
	s.mux.HandleFunc("POST /api/v1/governance/checklists", reviewAuth(s.handleCreateChecklist))
	s.mux.HandleFunc("POST /api/v1/governance/checklists/{id}/approve", reviewAuth(s.handleApproveChecklist))

	s.mux.HandleFunc("GET /api/v1/governance/inspections", anyAuth(s.handleListInspections))
	s.mux.HandleFunc("POST /api/v1/governance/inspections", govWrite(s.handleCreateInspection))
	s.mux.HandleFunc("GET /api/v1/governance/inspections/{id}", anyAuth(s.handleGetInspection))
	s.mux.HandleFunc("PATCH /api/v1/governance/inspections/{id}/items/{itemId}", govWrite(s.handleUpdateInspectionItem))
	s.mux.HandleFunc("POST /api/v1/governance/inspections/{id}/complete", govWrite(s.handleCompleteInspection))

	s.mux.HandleFunc("GET /api/v1/governance/rectifications", anyAuth(s.handleListRectifications))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications", govWrite(s.handleCreateRectification))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/{id}/start", rectSubmitAuth(s.handleStartRectification))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/{id}/submit", rectSubmitAuth(s.handleSubmitRectification))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/{id}/verify", reviewAuth(s.handleVerifyRectification))

	s.mux.HandleFunc("GET /api/v1/governance/incidents", anyAuth(s.handleListIncidents))
	s.mux.HandleFunc("POST /api/v1/governance/incidents", govWrite(s.handleCreateIncident))
	s.mux.HandleFunc("POST /api/v1/governance/access-audit", govWrite(s.handleAccessAudit))

	s.mux.HandleFunc("GET /api/v1/governance/reports/monthly", anyAuth(s.handleMonthlyReport))
	s.mux.HandleFunc("GET /api/v1/governance/reports/monthly/snapshots", anyAuth(s.handleListReportSnapshots))
	s.mux.HandleFunc("POST /api/v1/governance/reports/monthly/archive", govWrite(s.handleArchiveMonthlyReport))

	s.mux.HandleFunc("GET /api/v1/governance/plans", anyAuth(s.handleListInspectionPlans))
	s.mux.HandleFunc("POST /api/v1/governance/plans/generate", reviewAuth(s.handleGenerateInspectionPlan))
	s.mux.HandleFunc("GET /api/v1/governance/settings", reviewAuth(s.handleGetGovernanceSettings))
	s.mux.HandleFunc("PUT /api/v1/governance/settings", adminAuth(s.handleSaveGovernanceSettings))
	s.mux.HandleFunc("POST /api/v1/catalog/import-netbox", adminAuth(s.handleImportNetBoxProfile))

	s.mux.HandleFunc("POST /api/v1/governance/attachments", rectSubmitAuth(s.handleUploadAttachment))
	s.mux.HandleFunc("GET /api/v1/governance/attachments/{id}", anyAuth(s.handleGetAttachment))

	s.registerGrafanaGovernanceRoutes(anyAuth, govWrite, reviewAuth, adminAuth)
}

func (s *Server) reportScopeKey(c *Claims) string {
	if c == nil {
		return "anonymous"
	}
	switch c.Role {
	case "site_owner":
		return "site_owner:" + c.UserID
	case "vendor":
		return "vendor:" + c.VendorID
	default:
		return "global"
	}
}

func (s *Server) handleGovOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	ov, err := s.pg.BuildGovernanceOverview(ctx, s.telemetryEnabled, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleListVendors(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.pg.ListVendors(ctx, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateVendor(w http.ResponseWriter, r *http.Request) {
	var v domain.Vendor
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.CreateVendor(r.Context(), &v); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(ClaimsFromContext(r.Context()), "vendor_created")
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleListCircuits(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	locID := r.URL.Query().Get("location_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if locID != "" && scope.Restricted && !scope.AllowsLocation(locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖职场专线"})
		return
	}
	items, err := s.pg.ListCircuits(ctx, locID, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCircuit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cClaim := ClaimsFromContext(ctx)
	var c domain.Circuit
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, cClaim, c.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场创建专线"})
		return
	}
	if err := s.pg.CreateCircuit(ctx, &c); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(cClaim, "circuit_created")
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleListZones(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	locID := r.URL.Query().Get("location_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if locID != "" && scope.Restricted && !scope.AllowsLocation(locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖职场工位区"})
		return
	}
	items, err := s.pg.ListZones(ctx, locID, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateZone(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var z domain.WorkplaceZone
	if err := json.NewDecoder(r.Body).Decode(&z); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, z.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场新增工位保障区"})
		return
	}
	if err := s.pg.CreateZone(ctx, &z); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, z)
}

func (s *Server) handleImportCircuitsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		CSVText string `json:"csv_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if c.Role == "site_owner" {
		rowsParsed, _ := store.ParseCircuitsCSV(body.CSVText)
		for _, row := range rowsParsed {
			if rid, err := s.pg.ResolveRoomIDByCode(ctx, row.LocationCode); err == nil && !s.canAccessRoom(ctx, c, rid) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "导入数据包含非管辖职场: " + row.LocationCode})
				return
			}
		}
	}
	applied, warnings, err := s.pg.ImportCircuitsCSV(ctx, body.CSVText)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

func (s *Server) handleIngestExternalIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		Source               string `json:"source"`
		LocationCode         string `json:"location_code"`
		LocationID           string `json:"location_id"`
		Title                string `json:"title"`
		Severity             string `json:"severity"`
		Category             string `json:"category"`
		Carrier              string `json:"carrier"`
		DeviceModel          string `json:"device_model"`
		AffectedWorkstations int    `json:"affected_workstations"`
		DowntimeMinutes      int    `json:"downtime_minutes"`
		RootCause            string `json:"root_cause"`
		ActionItems          string `json:"action_items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	locID := body.LocationID
	if locID == "" && body.LocationCode != "" {
		resolved, err := s.pg.ResolveRoomIDByCode(ctx, body.LocationCode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown location_code"})
			return
		}
		locID = resolved
	}
	if !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权为非管辖职场推送故障记录"})
		return
	}
	sev := body.Severity
	if sev != "p1" && sev != "p2" && sev != "p3" && sev != "p4" {
		sev = "p3"
	}
	cat := body.Category
	if cat == "" {
		cat = "circuit_outage"
	}
	rootCause := body.RootCause
	if body.Source != "" {
		rootCause = "[" + body.Source + "] " + rootCause
	}
	inc := &domain.Incident{
		LocationID:           locID,
		Title:                body.Title,
		Severity:             sev,
		Category:             cat,
		Carrier:              body.Carrier,
		DeviceModel:          body.DeviceModel,
		AffectedWorkstations: body.AffectedWorkstations,
		DowntimeMinutes:      body.DowntimeMinutes,
		RootCause:            rootCause,
		ActionItems:          body.ActionItems,
		CreatedBy:            c.Username,
	}
	if err := s.pg.CreateIncident(ctx, inc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, inc)
}

func (s *Server) handleListChecklists(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListChecklists(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateChecklist(w http.ResponseWriter, r *http.Request) {
	var tpl domain.ChecklistTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	tpl.CreatedBy = ClaimsFromContext(r.Context()).Username
	if err := s.pg.CreateChecklist(r.Context(), &tpl); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, tpl)
}

func (s *Server) handleApproveChecklist(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	if err := s.pg.ApproveChecklist(r.Context(), r.PathValue("id"), c.Username); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "checklist_approved")
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (s *Server) handleListInspections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	locID := r.URL.Query().Get("location_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if locID != "" && scope.Restricted && !scope.AllowsLocation(locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看非管辖职场飞检记录"})
		return
	}
	items, err := s.pg.ListInspections(ctx, locID, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var ins domain.Inspection
	if err := json.NewDecoder(r.Body).Decode(&ins); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, ins.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权为非管辖职场创建飞检单"})
		return
	}
	if ins.Inspector == "" {
		ins.Inspector = c.Username
	}
	if err := s.pg.CreateInspection(ctx, &ins); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	det, _ := s.pg.GetInspectionDetail(ctx, ins.ID)
	writeJSON(w, http.StatusCreated, det)
}

func (s *Server) handleGetInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	det, err := s.pg.GetInspectionDetail(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, ClaimsFromContext(ctx), det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权访问非管辖职场飞检单"})
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handleUpdateInspectionItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	inspID := r.PathValue("id")
	det, err := s.pg.GetInspectionDetail(ctx, inspID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权修改非管辖职场检查项"})
		return
	}
	var patch domain.InspectionItemPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateInspectionItem(ctx, inspID, r.PathValue("itemId"), patch); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleCompleteInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	inspID := r.PathValue("id")
	det, err := s.pg.GetInspectionDetail(ctx, inspID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	if !s.canAccessRoom(ctx, c, det.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权完结非管辖职场飞检单"})
		return
	}
	var body struct {
		Summary string `json:"summary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	score, autoRects, err := s.pg.CompleteInspection(ctx, inspID, c.Username, body.Summary)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "inspection_completed")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "completed",
		"score_pct":           score,
		"auto_rectifications": autoRects,
	})
}

func (s *Server) handleListRectifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	vendorFilter := r.URL.Query().Get("vendor_id")
	scope := s.resolveGovernanceScope(ctx, c)
	if c.Role == "vendor" {
		if c.VendorID == "" {
			writeJSON(w, http.StatusOK, map[string]any{"items": []domain.Rectification{}})
			return
		}
		vendorFilter = c.VendorID
	}
	items, err := s.pg.ListRectifications(ctx, r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), vendorFilter, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var rec domain.Rectification
	if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, rec.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场下发整改单"})
		return
	}
	rec.CreatedBy = c.Username
	if err := s.pg.CreateRectification(ctx, &rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleStartRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.pg.GetRectificationScope(ctx, rectID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
		return
	}
	if c.Role == "site_owner" && !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权操作非管辖职场整改单"})
		return
	}
	var body struct {
		Notes string `json:"notes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	vendorGuard := ""
	if c.Role == "vendor" {
		vendorGuard = c.VendorID
	}
	if err := s.pg.StartRectification(ctx, rectID, c.Username, vendorGuard, body.Notes); err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			code = http.StatusForbidden
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "in_progress"})
}

func (s *Server) handleSubmitRectification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	rectID := r.PathValue("id")
	locID, _, err := s.pg.GetRectificationScope(ctx, rectID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "rectification not found"})
		return
	}
	if c.Role == "site_owner" && !s.canAccessRoom(ctx, c, locID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权提交非管辖职场整改单"})
		return
	}
	var body struct {
		FixNotes        string   `json:"fix_notes"`
		FixEvidenceURLs []string `json:"fix_evidence_urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	vendorGuard := ""
	if c.Role == "vendor" {
		vendorGuard = c.VendorID
	}
	if err := s.pg.SubmitRectification(ctx, rectID, c.Username, vendorGuard, body.FixNotes, body.FixEvidenceURLs); err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "forbidden") {
			code = http.StatusForbidden
		}
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "submitted"})
}

func (s *Server) handleVerifyRectification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision    string `json:"decision"` // verified | rejected
		VerifyNotes string `json:"verify_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	c := ClaimsFromContext(r.Context())
	if err := s.pg.VerifyRectification(r.Context(), r.PathValue("id"), c.Username, body.Decision, body.VerifyNotes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "rectification_"+body.Decision)
	writeJSON(w, http.StatusOK, map[string]string{"status": body.Decision})
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	q := r.URL.Query()
	scope := s.resolveGovernanceScope(ctx, c)
	vendorQ := q.Get("vendor_id")
	if c.Role == "vendor" {
		vendorQ = c.VendorID
	}
	items, err := s.pg.ListIncidents(ctx, q.Get("category"), q.Get("carrier"), q.Get("device_model"), vendorQ, q.Get("profile_id"), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var inc domain.Incident
	if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.canAccessRoom(ctx, c, inc.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权在非管辖职场登记故障复盘"})
		return
	}
	inc.CreatedBy = c.Username
	if err := s.pg.CreateIncident(ctx, &inc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "incident_created")
	writeJSON(w, http.StatusCreated, inc)
}

func (s *Server) handleAccessAudit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		LocationID   *string `json:"location_id"`
		BadgeText    string  `json:"badge_text"`
		DepartedText string  `json:"departed_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if body.LocationID != nil && *body.LocationID != "" && !s.canAccessRoom(ctx, c, *body.LocationID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权对非管辖职场执行门禁比对"})
		return
	}
	res := store.RunAccessAudit(strings.Split(body.BadgeText, "\n"), strings.Split(body.DepartedText, "\n"))
	s.pg.SaveAccessAuditRecord(ctx, body.LocationID, c.Username, res)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMonthlyReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	rep, err := s.pg.BuildMonthlyReport(ctx, r.URL.Query().Get("month"), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rep.ScopeKey = s.reportScopeKey(c)
	switch strings.ToLower(r.URL.Query().Get("format")) {
	case "markdown":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="workplace-governance-report-`+rep.Month+`.md"`)
		_, _ = w.Write([]byte(rep.Markdown))
		return
	case "pdf", "print":
		autoPrint := r.URL.Query().Get("autoprint") != "0"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="workplace-governance-report-`+rep.Month+`.html"`)
		_, _ = w.Write([]byte(store.RenderMonthlyReportPrintHTML(rep, autoPrint)))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleArchiveMonthlyReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		Month string `json:"month"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope := s.resolveGovernanceScope(ctx, c)
	snap, err := s.pg.ArchiveMonthlyReport(ctx, body.Month, c.Username, s.reportScopeKey(c), scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "monthly_report_archived")
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleListReportSnapshots(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scopeKey := s.reportScopeKey(c)
	if c.Role == "admin" || c.Role == "reviewer" {
		scopeKey = ""
	}
	items, err := s.pg.ListMonthlyReportSnapshots(ctx, scopeKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListInspectionPlans(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.pg.ListInspectionPlans(ctx, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGenerateInspectionPlan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		Month             string  `json:"month"`
		TargetCoveragePct float64 `json:"target_coverage_pct"`
		RandomSeed        int64   `json:"random_seed"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope := s.resolveGovernanceScope(ctx, c)
	plan, err := s.pg.GenerateInspectionPlan(ctx, body.Month, c.Username, body.TargetCoveragePct, body.RandomSeed, scope)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (s *Server) handleGetGovernanceSettings(w http.ResponseWriter, r *http.Request) {
	weights := s.pg.GetGovernanceRiskWeights(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"risk_weights": weights})
}

func (s *Server) handleSaveGovernanceSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RiskWeights domain.RiskWeightsConfig `json:"risk_weights"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.SaveGovernanceRiskWeights(r.Context(), ClaimsFromContext(r.Context()).Username, body.RiskWeights); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleImportNetBoxProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAMLText string `json:"yaml_text"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAMLText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml_text is required"})
		return
	}
	slug, outYAML, err := profile.ConvertNetBoxDeviceTypeYAML([]byte(body.YAMLText), body.Category)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dest := filepath.Join(s.catalogDir, "profiles", slug+".yaml")
	if err := os.WriteFile(dest, []byte(outYAML), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if reg, loadErr := profile.LoadDir(filepath.Join(s.catalogDir, "profiles")); loadErr == nil {
		_ = s.pg.SyncProfiles(r.Context(), reg.All())
	}
	writeJSON(w, http.StatusCreated, map[string]string{"slug": slug, "yaml": outYAML})
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	const maxUploadBytes = 12 << 20 // 10 MiB file + multipart overhead
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large or invalid multipart"})
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing file field"})
		return
	}
	defer file.Close()

	// Sniff actual file magic bytes & strictly whitelist safe image/PDF formats (blocks HTML/SVG XSS!)
	head := make([]byte, 512)
	hn, _ := io.ReadFull(file, head)
	head = head[:hn]
	safeExt, safeMIME, validType := sniffSafeAttachmentType(head, filepath.Ext(hdr.Filename))
	if !validType {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅允许上传 JPG / PNG / WEBP / HEIC 图片或 PDF 文件（已拦截潜在脚本文件）"})
		return
	}

	locIDStr := strings.TrimSpace(r.FormValue("location_id"))
	entityType := strings.TrimSpace(r.FormValue("entity_type"))
	entityIDStr := strings.TrimSpace(r.FormValue("entity_id"))
	var vendorIDPtr *string
	if c.Role == "vendor" && c.VendorID != "" {
		v := c.VendorID
		vendorIDPtr = &v
	}
	if entityType == "rectification" && entityIDStr != "" {
		if rLoc, rVend, rErr := s.pg.GetRectificationScope(ctx, entityIDStr); rErr == nil {
			locIDStr = rLoc
			if rVend != "" {
				vendorIDPtr = &rVend
			}
		}
	}
	if locIDStr != "" && c.Role == "site_owner" && !s.canAccessRoom(ctx, c, locIDStr) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权向非管辖职场上传证据文件"})
		return
	}

	if err := os.MkdirAll(s.uploadDir, 0o750); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "prepare upload dir failed"})
		return
	}
	rnd := make([]byte, 12)
	_, _ = rand.Read(rnd)
	safeName := hex.EncodeToString(rnd) + safeExt
	destPath := filepath.Join(s.uploadDir, safeName)

	out, err := os.Create(destPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "save file failed"})
		return
	}
	writtenHead, err := out.Write(head)
	if err != nil {
		_ = out.Close()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "write file failed"})
		return
	}
	n, err := io.Copy(out, io.LimitReader(file, (10<<20)-int64(writtenHead)))
	_ = out.Close()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "write file failed"})
		return
	}

	var locPtr, entityPtr *string
	if locIDStr != "" {
		locPtr = &locIDStr
	}
	if entityIDStr != "" {
		entityPtr = &entityIDStr
	}
	att := &domain.Attachment{
		FileName:    filepath.Base(hdr.Filename),
		ContentType: safeMIME,
		SizeBytes:   int64(writtenHead) + n,
		StoragePath: safeName,
		UploadedBy:  c.Username,
		LocationID:  locPtr,
		EntityType:  entityType,
		EntityID:    entityPtr,
		VendorID:    vendorIDPtr,
	}
	if err := s.pg.InsertAttachment(ctx, att); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        att.ID,
		"file_name": att.FileName,
		"url":       "/api/v1/governance/attachments/" + att.ID,
	})
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	att, err := s.pg.GetAttachment(ctx, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	// Strict scope check on attachment download
	if c.Role == "vendor" {
		if att.UploadedBy != c.Username && (att.VendorID == nil || *att.VendorID != c.VendorID) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载非本司整改证据附件"})
			return
		}
	} else if c.Role == "site_owner" {
		if att.LocationID != nil && *att.LocationID != "" {
			if !s.canAccessRoom(ctx, c, *att.LocationID) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载非管辖职场附件"})
				return
			}
		} else if att.UploadedBy != c.Username {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权下载未绑定职场的他方附件"})
			return
		}
	}

	fullPath := filepath.Join(s.uploadDir, filepath.Base(att.StoragePath))
	safeFile := strings.NewReplacer(`"`, "", `\`, "", "\n", "", "\r", "").Replace(filepath.Base(att.FileName))
	if safeFile == "" {
		safeFile = "evidence"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeFile))
	if att.ContentType != "" {
		w.Header().Set("Content-Type", att.ContentType)
	}
	http.ServeFile(w, r, fullPath)
}

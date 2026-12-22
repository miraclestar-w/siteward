package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerGovernanceRoutes() {
	anyAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole(nil, h) }
	govWrite := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer", "site_owner"}, h)
	}
	reviewAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "reviewer"}, h)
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
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/{id}/submit", rectSubmitAuth(s.handleSubmitRectification))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/{id}/verify", reviewAuth(s.handleVerifyRectification))

	s.mux.HandleFunc("GET /api/v1/governance/incidents", anyAuth(s.handleListIncidents))
	s.mux.HandleFunc("POST /api/v1/governance/incidents", govWrite(s.handleCreateIncident))
	s.mux.HandleFunc("POST /api/v1/governance/access-audit", govWrite(s.handleAccessAudit))
	s.mux.HandleFunc("GET /api/v1/governance/reports/monthly", anyAuth(s.handleMonthlyReport))

	s.mux.HandleFunc("POST /api/v1/governance/attachments", rectSubmitAuth(s.handleUploadAttachment))
	s.mux.HandleFunc("GET /api/v1/governance/attachments/{id}", anyAuth(s.handleGetAttachment))
}

func (s *Server) handleGovOverview(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	var scopes []string
	if c.Role == "site_owner" {
		scopes = c.SiteScopes
	}
	ov, err := s.pg.BuildGovernanceOverview(r.Context(), s.telemetryEnabled, scopes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleListVendors(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListVendors(r.Context())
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
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleListCircuits(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListCircuits(r.Context(), r.URL.Query().Get("location_id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCircuit(w http.ResponseWriter, r *http.Request) {
	var c domain.Circuit
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.CreateCircuit(r.Context(), &c); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleListZones(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListZones(r.Context(), r.URL.Query().Get("location_id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateZone(w http.ResponseWriter, r *http.Request) {
	var z domain.WorkplaceZone
	if err := json.NewDecoder(r.Body).Decode(&z); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.CreateZone(r.Context(), &z); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, z)
}

func (s *Server) handleImportCircuitsCSV(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CSVText string `json:"csv_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	applied, warnings, err := s.pg.ImportCircuitsCSV(r.Context(), body.CSVText)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

func (s *Server) handleIngestExternalIncident(w http.ResponseWriter, r *http.Request) {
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
		resolved, err := s.pg.ResolveRoomIDByCode(r.Context(), body.LocationCode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown location_code"})
			return
		}
		locID = resolved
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
		CreatedBy:            ClaimsFromContext(r.Context()).Username,
	}
	if err := s.pg.CreateIncident(r.Context(), inc); err != nil {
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
	if err := s.pg.ApproveChecklist(r.Context(), r.PathValue("id"), ClaimsFromContext(r.Context()).Username); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (s *Server) handleListInspections(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListInspections(r.Context(), r.URL.Query().Get("location_id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateInspection(w http.ResponseWriter, r *http.Request) {
	var ins domain.Inspection
	if err := json.NewDecoder(r.Body).Decode(&ins); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if ins.Inspector == "" {
		ins.Inspector = ClaimsFromContext(r.Context()).Username
	}
	if err := s.pg.CreateInspection(r.Context(), &ins); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	det, _ := s.pg.GetInspectionDetail(r.Context(), ins.ID)
	writeJSON(w, http.StatusCreated, det)
}

func (s *Server) handleGetInspection(w http.ResponseWriter, r *http.Request) {
	det, err := s.pg.GetInspectionDetail(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "inspection not found"})
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (s *Server) handleUpdateInspectionItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Result        string   `json:"result"`
		MeasuredValue string   `json:"measured_value"`
		ScannedCode   string   `json:"scanned_code"`
		Notes         string   `json:"notes"`
		PhotoURLs     []string `json:"photo_urls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.pg.UpdateInspectionItem(r.Context(), r.PathValue("itemId"), body.Result, body.MeasuredValue, body.ScannedCode, body.Notes, body.PhotoURLs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleCompleteInspection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Summary string `json:"summary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	score, err := s.pg.CompleteInspection(r.Context(), r.PathValue("id"), body.Summary)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "completed", "score_pct": score})
}

func (s *Server) handleListRectifications(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
	vendorFilter := r.URL.Query().Get("vendor_id")
	var scopes []string
	// Enforce strict vendor & site_owner scope isolation!
	if c.Role == "vendor" {
		if c.VendorID == "" {
			writeJSON(w, http.StatusOK, map[string]any{"items": []domain.Rectification{}})
			return
		}
		vendorFilter = c.VendorID
	} else if c.Role == "site_owner" {
		scopes = c.SiteScopes
	}
	items, err := s.pg.ListRectifications(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("location_id"), vendorFilter, scopes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateRectification(w http.ResponseWriter, r *http.Request) {
	var rec domain.Rectification
	if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rec.CreatedBy = ClaimsFromContext(r.Context()).Username
	if err := s.pg.CreateRectification(r.Context(), &rec); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleSubmitRectification(w http.ResponseWriter, r *http.Request) {
	c := ClaimsFromContext(r.Context())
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
	if err := s.pg.SubmitRectification(r.Context(), r.PathValue("id"), c.Username, vendorGuard, body.FixNotes, body.FixEvidenceURLs); err != nil {
		code := http.StatusInternalServerError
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
	if err := s.pg.VerifyRectification(r.Context(), r.PathValue("id"), ClaimsFromContext(r.Context()).Username, body.Decision, body.VerifyNotes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": body.Decision})
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.pg.ListIncidents(r.Context(), q.Get("category"), q.Get("carrier"), q.Get("device_model"), q.Get("vendor_id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateIncident(w http.ResponseWriter, r *http.Request) {
	var inc domain.Incident
	if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	inc.CreatedBy = ClaimsFromContext(r.Context()).Username
	if err := s.pg.CreateIncident(r.Context(), &inc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, inc)
}

func (s *Server) handleAccessAudit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BadgeText    string `json:"badge_text"`
		DepartedText string `json:"departed_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	res := store.RunAccessAudit(strings.Split(body.BadgeText, "\n"), strings.Split(body.DepartedText, "\n"))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMonthlyReport(w http.ResponseWriter, r *http.Request) {
	rep, err := s.pg.BuildMonthlyReport(r.Context(), r.URL.Query().Get("month"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if r.URL.Query().Get("format") == "markdown" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="workplace-governance-report-`+rep.Month+`.md"`)
		_, _ = w.Write([]byte(rep.Markdown))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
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

	if err := os.MkdirAll(s.uploadDir, 0o750); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "prepare upload dir failed"})
		return
	}
	rnd := make([]byte, 12)
	_, _ = rand.Read(rnd)
	ext := filepath.Ext(hdr.Filename)
	if len(ext) > 8 {
		ext = ".bin"
	}
	safeName := hex.EncodeToString(rnd) + ext
	destPath := filepath.Join(s.uploadDir, safeName)

	out, err := os.Create(destPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "save file failed"})
		return
	}
	n, err := io.Copy(out, io.LimitReader(file, 10<<20))
	_ = out.Close()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "write file failed"})
		return
	}

	att := &domain.Attachment{
		FileName:    hdr.Filename,
		ContentType: hdr.Header.Get("Content-Type"),
		SizeBytes:   n,
		StoragePath: safeName,
		UploadedBy:  ClaimsFromContext(r.Context()).Username,
	}
	if err := s.pg.InsertAttachment(r.Context(), att); err != nil {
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
	att, err := s.pg.GetAttachment(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	fullPath := filepath.Join(s.uploadDir, filepath.Base(att.StoragePath))
	if att.ContentType != "" {
		w.Header().Set("Content-Type", att.ContentType)
	}
	http.ServeFile(w, r, fullPath)
}

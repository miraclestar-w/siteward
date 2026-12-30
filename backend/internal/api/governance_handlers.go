package api

import (
	"encoding/json"
	"net/http"

	"dcim/internal/domain"
	"dcim/internal/service"
	"errors"
)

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
	s.mux.HandleFunc("PATCH /api/v1/governance/checklists/{id}", reviewAuth(s.handleUpdateChecklist))
	s.mux.HandleFunc("DELETE /api/v1/governance/checklists/{id}", reviewAuth(s.handleDeleteChecklist))
	s.mux.HandleFunc("POST /api/v1/governance/checklists/{id}/clone", reviewAuth(s.handleCloneChecklist))
	s.mux.HandleFunc("POST /api/v1/governance/checklists/{id}/archive", reviewAuth(s.handleArchiveChecklist))
	s.mux.HandleFunc("POST /api/v1/governance/checklists/import-builtin", reviewAuth(s.handleImportBuiltinChecklists))
	s.mux.HandleFunc("POST /api/v1/governance/checklists/{id}/approve", reviewAuth(s.handleApproveChecklist))

	s.mux.HandleFunc("GET /api/v1/governance/inspections", anyAuth(s.handleListInspections))
	s.mux.HandleFunc("POST /api/v1/governance/inspections", govWrite(s.handleCreateInspection))
	s.mux.HandleFunc("GET /api/v1/governance/inspections/{id}", anyAuth(s.handleGetInspection))
	s.mux.HandleFunc("PATCH /api/v1/governance/inspections/{id}/items/{itemId}", govWrite(s.handleUpdateInspectionItem))
	s.mux.HandleFunc("POST /api/v1/governance/inspections/{id}/complete", govWrite(s.handleCompleteInspection))

	s.mux.HandleFunc("GET /api/v1/governance/rectifications", anyAuth(s.handleListRectifications))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications", govWrite(s.handleCreateRectification))
	s.mux.HandleFunc("POST /api/v1/governance/rectifications/batch", reviewAuth(s.handleBatchRectifications))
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

	uploadAuth := func(h http.HandlerFunc) http.HandlerFunc {
		return s.auth.RequireRole([]string{"admin", "operator", "reviewer", "site_owner", "vendor"}, h)
	}
	s.mux.HandleFunc("POST /api/v1/governance/attachments", uploadAuth(s.handleUploadAttachment))
	s.mux.HandleFunc("GET /api/v1/governance/attachments/{id}", anyAuth(s.handleGetAttachment))

	s.registerGrafanaGovernanceRoutes(anyAuth, govWrite, reviewAuth, adminAuth)
}

func (s *Server) reportScopeKey(c *Claims) string {
	if c == nil {
		return "anonymous"
	}
	if c.Role == "vendor" {
		return "vendor:" + c.VendorID
	}
	if _, restricted := c.AllowedRoomSet(); restricted {
		return c.Role + ":" + c.UserID
	}
	return "global"
}

func (s *Server) handleGovOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	ov, err := s.governanceOverview.Get(ctx, s.telemetryEnabled, scope)
	if err != nil {
		writeInternalError(w, "governance.overview", err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleListVendors(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.ledger.ListVendors(ctx, scope)
	if err != nil {
		writeInternalError(w, "vendors.list", err)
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
	if err := s.ledger.CreateVendor(r.Context(), &v, ClaimsFromContext(r.Context()).Username); err != nil {
		writeInternalError(w, "vendors.create", err)
		return
	}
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
	items, err := s.ledger.ListCircuits(ctx, locID, scope)
	if err != nil {
		writeInternalError(w, "circuits.list", err)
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
	if err := domain.ValidateFailoverMeasurement(c.LastFailoverSec, c.LastFailoverTested); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.ledger.CreateCircuit(ctx, &c, cClaim.Username); err != nil {
		writeInternalError(w, "circuits.create", err)
		return
	}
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
	items, err := s.ledger.ListZones(ctx, locID, scope)
	if err != nil {
		writeInternalError(w, "zones.list", err)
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
	if err := s.ledger.CreateZone(ctx, &z); err != nil {
		writeInternalError(w, "zones.create", err)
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

	_, restricted := s.resolveAllowedRooms(ctx, c)
	applied, warnings, err := s.ledger.ImportCSV(ctx, body.CSVText, service.CircuitImportPolicy{Restricted: restricted, Authorize: func(room string) bool { return s.canAccessRoom(ctx, c, room) }})
	if err != nil {
		var scopeError *service.LedgerScopeError
		if errors.As(err, &scopeError) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "circuits.import_csv", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "warnings": warnings})
}

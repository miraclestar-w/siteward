package api

import (
	"dcim/internal/domain"
	"encoding/json"
	"net/http"
)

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
		writeInternalError(w, "incidents.list", err)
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
		writeInternalError(w, "incidents.create", err)
		return
	}
	s.autoSyncWikiAsync(c, "incident_created")
	writeJSON(w, http.StatusCreated, inc)
}

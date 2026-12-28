package api

import (
	"dcim/internal/domain"
	"dcim/internal/service"
	"encoding/json"
	"errors"
	"net/http"
)

func (s *Server) handleIngestExternalIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var input domain.ExternalIncidentInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	incident, err := s.incidents.ImportExternal(ctx, input, c.Username, func(location string) bool { return s.canAccessRoom(ctx, c, location) })
	if err != nil {
		var inputError *service.IncidentInputError
		var scopeError *service.IncidentScopeError
		if errors.As(err, &inputError) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if errors.As(err, &scopeError) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "governance", err)
		return
	}
	writeJSON(w, http.StatusCreated, incident)
}

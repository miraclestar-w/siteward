package api

import (
	"dcim/internal/domain"
	"dcim/internal/service"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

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
	res := s.operations.Audit(ctx, body.LocationID, c.Username, body.BadgeText, body.DepartedText)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetGovernanceSettings(w http.ResponseWriter, r *http.Request) {
	weights := s.operations.GetWeights(r.Context())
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
	if err := s.operations.SaveWeights(r.Context(), ClaimsFromContext(r.Context()).Username, body.RiskWeights); err != nil {
		var validation *domain.RiskWeightsValidationError
		if errors.As(err, &validation) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleImportNetBoxProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		YAMLText string `json:"yaml_text"`
		Category string `json:"category"`
		Preview  bool   `json:"preview"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.YAMLText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yaml_text is required"})
		return
	}
	result, err := s.netbox.Import(r.Context(), requestActor(r), body.YAMLText, body.Category, body.Preview)
	if err != nil {
		var conversion *service.NetBoxConversionError
		if errors.As(err, &conversion) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		var conflict *domain.ProfileConflictError
		if errors.As(err, &conflict) {
			writeJSON(w, http.StatusConflict, conflict)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Preview {
		writeJSON(w, http.StatusOK, map[string]any{"slug": result.Profile.Slug, "profile": result.Profile, "yaml": result.YAML})
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"slug": result.Profile.Slug, "created": result.Created, "profile": result.Profile, "yaml": result.YAML})
}

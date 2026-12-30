package api

import (
	"encoding/json"
	"net/http"
)

func (s *Server) handleListInspectionPlans(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	items, err := s.plans.List(ctx, scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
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
	plan, err := s.plans.Generate(ctx, body.Month, c.Username, body.TargetCoveragePct, body.RandomSeed, scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

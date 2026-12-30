package api

import (
	"fmt"
	"net/http"
	"strings"
)

func (s *Server) registerEvidenceBundleRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/governance/reports/monthly/evidence-bundle.zip", anyAuth(s.handleExportMonthlyEvidenceBundle))
}
func (s *Server) handleExportMonthlyEvidenceBundle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	rep, zipBytes, err := s.reports.ExportEvidence(ctx, strings.TrimSpace(r.URL.Query().Get("month")), c.Username, s.reportScopeKey(c), scope)
	if err != nil {
		writeInternalError(w, "governance.evidence_bundle", err)
		return
	}
	filename := fmt.Sprintf("siteward-evidence-bundle-%s.zip", rep.Month)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBytes)
}

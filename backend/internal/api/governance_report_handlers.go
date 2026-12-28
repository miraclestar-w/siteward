package api

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (s *Server) handleMonthlyReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	rep, err := s.reports.Build(ctx, r.URL.Query().Get("month"), s.reportScopeKey(c), scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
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
		_, _ = w.Write([]byte(s.reports.PrintHTML(rep, autoPrint)))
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
	snap, err := s.reports.Archive(ctx, body.Month, c.Username, s.reportScopeKey(c), scope)
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleListReportSnapshots(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scopeKey := s.reportScopeKey(c)
	if c.Role == "admin" || c.Role == "reviewer" {
		scopeKey = ""
	}
	items, err := s.reports.ListSnapshots(ctx, scopeKey, s.resolveGovernanceScope(ctx, c))
	if err != nil {
		writeInternalError(w, "governance_report", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

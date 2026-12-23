package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerWikiRoutes() {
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

	s.mux.HandleFunc("GET /api/v1/governance/wiki/overview", anyAuth(s.handleWikiOverview))
	s.mux.HandleFunc("GET /api/v1/governance/wiki/pages/versions", anyAuth(s.handleListWikiPageVersions))
	s.mux.HandleFunc("PUT /api/v1/governance/wiki/pages", reviewAuth(s.handleSaveManualWikiPage))
	s.mux.HandleFunc("POST /api/v1/governance/wiki/pages/reset", reviewAuth(s.handleResetManualWikiPage))
	s.mux.HandleFunc("GET /api/v1/governance/wiki/export.zip", anyAuth(s.handleWikiExportZIP))
	s.mux.HandleFunc("POST /api/v1/governance/wiki/sync", reviewAuth(s.handleWikiSync))
	s.mux.HandleFunc("GET /api/v1/governance/wiki/config", adminAuth(s.handleGetWikiConfig))
	s.mux.HandleFunc("PUT /api/v1/governance/wiki/config", adminAuth(s.handleSaveWikiConfig))

	s.mux.HandleFunc("GET /api/v1/governance/qa", anyAuth(s.handleListQAs))
	s.mux.HandleFunc("POST /api/v1/governance/qa", govWrite(s.handleCreateQA))
	s.mux.HandleFunc("PATCH /api/v1/governance/qa/{id}", govWrite(s.handleUpdateQA))
	s.mux.HandleFunc("POST /api/v1/governance/incidents/{id}/promote-qa", govWrite(s.handlePromoteIncidentToQA))
}

func (s *Server) autoSyncWikiAsync(c *Claims, reason string) {
	if s.pg == nil {
		return
	}
	actor := "system"
	if c != nil && c.Username != "" {
		actor = c.Username
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cfg, err := s.pg.GetWikiConfig(bgCtx)
		if err != nil || cfg == nil || !cfg.Enabled || !cfg.AutoSyncOnClose {
			return
		}
		_, _ = s.pg.SyncWiki(bgCtx, "admin", "global", nil, actor, "auto:"+reason, s.telemetryEnabled)
	}()
}

func (s *Server) handleListWikiPageVersions(w http.ResponseWriter, r *http.Request) {
	docKey := strings.TrimSpace(r.URL.Query().Get("doc_key"))
	if docKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "doc_key is required"})
		return
	}
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	role := ""
	if c != nil {
		role = c.Role
	}
	pages, err := s.pg.BuildWikiDocuments(ctx, role, s.reportScopeKey(c), scope, s.telemetryEnabled)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	allowed := false
	for _, p := range pages {
		if p.DocKey == docKey {
			allowed = true
			break
		}
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "无权查看该文档历史版本"})
		return
	}
	items, err := s.pg.ListWikiPageVersions(ctx, docKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleWikiOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	role := ""
	if c != nil {
		role = c.Role
	}
	pages, err := s.pg.BuildWikiDocuments(ctx, role, s.reportScopeKey(c), scope, s.telemetryEnabled)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	qas, err := s.pg.ListQAs(ctx, "", "", "", "")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	runs, err := s.pg.ListWikiRuns(ctx, 15)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, domain.WikiOverviewPayload{
		Pages: pages,
		QAs:   qas,
		Runs:  runs,
	})
}

func (s *Server) handleWikiExportZIP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	role := ""
	if c != nil {
		role = c.Role
	}
	pages, err := s.pg.BuildWikiDocuments(ctx, role, s.reportScopeKey(c), scope, s.telemetryEnabled)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rawZip, err := store.BuildWikiZIPBytes(pages)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="siteward-wiki-ledger.zip"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rawZip)
}

func (s *Server) handleWikiSync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	actor := "system"
	role := "admin"
	if c != nil {
		actor = c.Username
		role = c.Role
	}
	run, err := s.pg.SyncWiki(ctx, role, s.reportScopeKey(c), scope, actor, "manual", s.telemetryEnabled)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleSaveManualWikiPage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DocKey   string `json:"doc_key"`
		Section  string `json:"section"`
		Title    string `json:"title"`
		Markdown string `json:"markdown"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	page, err := s.pg.SaveManualWikiPage(r.Context(), body.DocKey, body.Section, body.Title, body.Markdown, actor)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "invalid") {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleResetManualWikiPage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DocKey string `json:"doc_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	actor := "admin"
	role := "admin"
	if c != nil {
		if c.Username != "" {
			actor = c.Username
		}
		if c.Role != "" {
			role = c.Role
		}
	}
	if err := s.pg.ResetManualWikiPage(ctx, body.DocKey, role, s.reportScopeKey(c), actor, scope, s.telemetryEnabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

func (s *Server) handleGetWikiConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.pg.GetWikiConfig(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, store.MaskWikiConfig(cfg))
}

func (s *Server) handleSaveWikiConfig(w http.ResponseWriter, r *http.Request) {
	var body domain.WikiSyncConfig
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if c := ClaimsFromContext(r.Context()); c != nil {
		body.UpdatedBy = c.Username
	}
	if err := s.pg.SaveWikiConfig(r.Context(), &body); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg, err := s.pg.GetWikiConfig(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
		return
	}
	writeJSON(w, http.StatusOK, store.MaskWikiConfig(cfg))
}

func (s *Server) handleListQAs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.pg.ListQAs(r.Context(), q.Get("category"), q.Get("q"), q.Get("device_model"), q.Get("carrier"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateQA(w http.ResponseWriter, r *http.Request) {
	var body domain.KnowledgeQA
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Question) == "" || strings.TrimSpace(body.AnswerMD) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "question and answer_md are required"})
		return
	}
	if c := ClaimsFromContext(r.Context()); c != nil {
		body.CreatedBy = c.Username
		body.UpdatedBy = c.Username
	}
	if err := s.pg.CreateQA(r.Context(), &body); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(ClaimsFromContext(r.Context()), "qa_created")
	writeJSON(w, http.StatusCreated, body)
}

func (s *Server) handleUpdateQA(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Category    *string  `json:"category"`
		Question    *string  `json:"question"`
		AnswerMD    *string  `json:"answer_md"`
		DeviceModel *string  `json:"device_model"`
		Carrier     *string  `json:"carrier"`
		Tags        []string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	actor := "admin"
	c := ClaimsFromContext(r.Context())
	if c != nil {
		actor = c.Username
	}
	if err := s.pg.UpdateQA(r.Context(), id, body.Category, body.Question, body.AnswerMD, body.DeviceModel, body.Carrier, body.Tags, actor); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "qa_updated")
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handlePromoteIncidentToQA(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	c := ClaimsFromContext(ctx)
	scope := s.resolveGovernanceScope(ctx, c)
	actor := "admin"
	if c != nil {
		actor = c.Username
	}
	qa, err := s.pg.PromoteIncidentToQA(ctx, id, actor, scope)
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "forbidden") {
			status = http.StatusForbidden
		} else if strings.Contains(err.Error(), "no rows") {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.autoSyncWikiAsync(c, "incident_promoted_qa")
	writeJSON(w, http.StatusCreated, qa)
}

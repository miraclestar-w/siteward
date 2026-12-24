package api

import (
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) registerSearchRoutes(anyAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/search", anyAuth(s.handleGlobalSearch))
}

func (s *Server) handleGlobalSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 120 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "搜索关键词长度不能超过 120 个字符"})
		return
	}
	limit := 6
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 20 {
		limit = 20
	}
	scope := s.resolveGovernanceScope(ctx, ClaimsFromContext(ctx))
	res, err := s.pg.GlobalSearch(ctx, q, limit, scope)
	if err != nil {
		writeInternalError(w, "search.global", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

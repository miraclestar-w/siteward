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

func (s *Server) registerAPITokenRoutes() {
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole([]string{"admin"}, h) }
	s.mux.HandleFunc("GET /api/v1/system/api-tokens", adminAuth(s.handleListAPITokens))
	s.mux.HandleFunc("POST /api/v1/system/api-tokens", adminAuth(s.handleCreateAPIToken))
	s.mux.HandleFunc("DELETE /api/v1/system/api-tokens/{id}", adminAuth(s.handleRevokeAPIToken))
}

func (s *Server) resolveAPITokenClaims(ctx context.Context, rawToken string) (*Claims, error) {
	if s.pg == nil {
		return nil, nil
	}
	tok, err := s.pg.LookupActiveAPIToken(ctx, rawToken)
	if err != nil || tok == nil {
		return nil, err
	}
	s.touchAPITokenThrottled(tok.ID)
	return &Claims{
		UserID:      "api_token:" + tok.ID,
		Username:    "token:" + tok.Name,
		DisplayName: "API Token · " + tok.Name,
		Role:        tok.Role,
		SiteScopes:  tok.SiteScopes,
	}, nil
}

// touchAPITokenThrottled updates last_used_at asynchronously at most once per minute per token
// to prevent high-QPS integrations from causing PostgreSQL write amplification.
func (s *Server) touchAPITokenThrottled(tokenID string) {
	if s.pg == nil || tokenID == "" {
		return
	}
	now := time.Now()
	s.apiTokenTouchMu.Lock()
	if len(s.apiTokenTouched) > 512 {
		for k, ts := range s.apiTokenTouched {
			if now.Sub(ts) > 5*time.Minute {
				delete(s.apiTokenTouched, k)
			}
		}
	}
	if prev, ok := s.apiTokenTouched[tokenID]; ok && now.Sub(prev) < time.Minute {
		s.apiTokenTouchMu.Unlock()
		return
	}
	s.apiTokenTouched[tokenID] = now
	s.apiTokenTouchMu.Unlock()

	go func(id string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.pg.TouchAPITokenLastUsed(ctx, id)
	}(tokenID)
}

func (s *Server) handleListAPITokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListAPITokens(r.Context())
	if err != nil {
		writeInternalError(w, "list_api_tokens", err)
		return
	}
	if items == nil {
		items = []domain.APIToken{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateAPIToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name          string   `json:"name"`
		Role          string   `json:"role"`
		SiteScopes    []string `json:"site_scopes"`
		ExpiresInDays int      `json:"expires_in_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "name is required")
		return
	}
	if body.Role == "" {
		body.Role = "viewer"
	}
	if !store.IsValidAPITokenRole(body.Role) {
		writeErr(w, http.StatusBadRequest, "role must be one of admin, reviewer, site_owner, viewer")
		return
	}
	if body.ExpiresInDays < 0 || body.ExpiresInDays > 3650 {
		writeErr(w, http.StatusBadRequest, "expires_in_days must be between 0 and 3650")
		return
	}
	var expiresAt *time.Time
	if body.ExpiresInDays > 0 {
		t := time.Now().Add(time.Duration(body.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}
	claims := ClaimsFromContext(r.Context())
	actor := "admin"
	if claims != nil && claims.Username != "" {
		actor = claims.Username
	}
	res, err := s.pg.CreateAPIToken(r.Context(), body.Name, body.Role, body.SiteScopes, expiresAt, actor)
	if err != nil {
		writeInternalError(w, "create_api_token", err)
		return
	}
	s.pg.RecordAudit(r.Context(), actor, "api_token_create", "api_token", res.Token.ID, map[string]any{
		"name":            res.Token.Name,
		"role":            res.Token.Role,
		"token_prefix":    res.Token.TokenPrefix,
		"expires_in_days": body.ExpiresInDays,
		"site_scopes":     res.Token.SiteScopes,
	})
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleRevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "missing token id")
		return
	}
	ok, err := s.pg.RevokeAPIToken(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid token id")
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "api token not found")
		return
	}
	actor := "admin"
	if claims := ClaimsFromContext(r.Context()); claims != nil && claims.Username != "" {
		actor = claims.Username
	}
	s.pg.RecordAudit(r.Context(), actor, "api_token_revoke", "api_token", id, map[string]any{"id": id})
	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked", "id": id})
}

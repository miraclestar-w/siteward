package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerSSORoutes() {
	adminAuth := func(h http.HandlerFunc) http.HandlerFunc { return s.auth.RequireRole([]string{"admin"}, h) }

	// Public SSO discovery + OAuth2/OIDC Authorization Code flow
	s.mux.HandleFunc("GET /api/v1/auth/sso/providers", s.handlePublicSSOProviders)
	s.mux.HandleFunc("GET /api/v1/auth/sso/login", s.handleSSOLoginStart)
	s.mux.HandleFunc("GET /api/v1/auth/sso/callback", s.handleSSOCallback)

	// Admin SSO provider configuration
	s.mux.HandleFunc("GET /api/v1/system/sso-providers", adminAuth(s.handleAdminListSSOProviders))
	s.mux.HandleFunc("PUT /api/v1/system/sso-providers/{provider}", adminAuth(s.handleAdminSaveSSOProvider))
}

func (s *Server) signSSOState(provider, nonce string, expUnix int64) string {
	payload := provider + "|" + nonce + "|" + strconv.FormatInt(expUnix, 10)
	mac := hmac.New(sha256.New, s.auth.secret)
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload + "|" + sig))
}

func (s *Server) verifySSOState(state string, expectedProvider string) error {
	raw, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil {
		return errors.New("invalid sso state encoding")
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 {
		return errors.New("malformed sso state")
	}
	prov, nonce, expStr, sig := parts[0], parts[1], parts[2], parts[3]
	if prov != expectedProvider {
		return errors.New("sso state provider mismatch")
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return errors.New("sso state expired")
	}
	payload := prov + "|" + nonce + "|" + expStr
	mac := hmac.New(sha256.New, s.auth.secret)
	mac.Write([]byte(payload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return errors.New("sso state signature mismatch")
	}
	return nil
}

func (s *Server) handlePublicSSOProviders(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListPublicSSOProviders(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []domain.SSOProviderPublic{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminListSSOProviders(w http.ResponseWriter, r *http.Request) {
	items, err := s.pg.ListAdminSSOProviders(r.Context())
	if err != nil {
		writeInternalError(w, "sso.list_admin", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminSaveSSOProvider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	var cfg domain.SSOProviderConfig
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cfg.Provider = provider
	if c := ClaimsFromContext(r.Context()); c != nil {
		cfg.UpdatedBy = c.Username
	}
	if err := s.pg.SaveSSOProvider(r.Context(), &cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (s *Server) handleSSOLoginStart(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider")))
	if provider == "" {
		provider = "oidc"
	}
	cfg, err := s.pg.GetSSOProviderRaw(r.Context(), provider)
	if err != nil || !cfg.Enabled || cfg.AuthorizeURL == "" || cfg.ClientID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "SSO 通道未启用或配置不完整"})
		return
	}
	if err := store.ValidateOutboundURL(cfg.AuthorizeURL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "SSO authorize_url 校验失败"})
		return
	}
	var rnd [16]byte
	_, _ = rand.Read(rnd[:])
	state := s.signSSOState(provider, hex.EncodeToString(rnd[:]), time.Now().Add(10*time.Minute).Unix())

	http.SetCookie(w, &http.Cookie{
		Name:     "siteward_sso_state",
		Value:    state,
		Path:     "/api/v1/auth/sso/callback",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	u, err := url.Parse(cfg.AuthorizeURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid authorize_url"})
		return
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	if cfg.RedirectURI != "" {
		q.Set("redirect_uri", cfg.RedirectURI)
	}
	if cfg.Scopes != "" {
		q.Set("scope", cfg.Scopes)
	}
	q.Set("state", state)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Server) handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider")))
	if provider == "" {
		provider = "oidc"
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if code == "" || state == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing sso code or state"})
		return
	}
	stateCookie, err := r.Cookie("siteward_sso_state")
	if err != nil || stateCookie.Value != state {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sso state cookie mismatch"})
		return
	}
	if err := s.verifySSOState(state, provider); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	// Clear state cookie once consumed
	http.SetCookie(w, &http.Cookie{
		Name:     "siteward_sso_state",
		Value:    "",
		Path:     "/api/v1/auth/sso/callback",
		HttpOnly: true,
		MaxAge:   -1,
	})

	cfg, err := s.pg.GetSSOProviderRaw(r.Context(), provider)
	if err != nil || !cfg.Enabled || cfg.TokenURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "SSO 通道未启用或缺少 token_url"})
		return
	}
	if err := store.ValidateOutboundURL(cfg.TokenURL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "SSO token_url 校验失败"})
		return
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", cfg.ClientID)
	form.Set("client_secret", cfg.ClientSecret)
	if cfg.RedirectURI != "" {
		form.Set("redirect_uri", cfg.RedirectURI)
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		writeInternalError(w, "sso.token_request", err)
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := store.OutboundHTTPClient().Do(req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SSO 令牌交换失败: " + err.Error()})
		return
	}
	defer func() { _ = resp.Body.Close() }()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if resp.StatusCode >= 300 {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SSO 令牌端点返回错误状态"})
		return
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(bodyBytes, &tokenResp); err != nil || (tokenResp.AccessToken == "" && tokenResp.IDToken == "") {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "SSO 令牌响应解析失败"})
		return
	}

	username, displayName, claimGroups := extractSSOIdentity(r, cfg, tokenResp.AccessToken, tokenResp.IDToken)
	resolvedRole, mapped := store.ResolveSSORole(claimGroups, cfg.RoleMapping, cfg.DefaultRole)
	user, err := s.pg.FindOrProvisionSSOUser(r.Context(), username, displayName, resolvedRole, cfg.AutoProvision, cfg.SyncRoleOnLogin && mapped)
	if err != nil {
		if s.metrics != nil {
			s.metrics.RecordAuthAttempt("sso_failed")
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	vendorID := ""
	if user.VendorID != nil {
		vendorID = *user.VendorID
	}
	token, err := s.auth.SignToken(user.ID, user.Username, user.DisplayName, user.Role, vendorID, user.SiteScopes)
	if err != nil {
		writeInternalError(w, "sso.sign_token", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "dcim_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   8 * 3600,
	})
	if s.metrics != nil {
		s.metrics.RecordAuthAttempt("sso_success")
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func extractSSOIdentity(r *http.Request, cfg *domain.SSOProviderConfig, accessToken, idToken string) (string, string, []string) {
	claims := map[string]any{}
	if cfg.UserInfoURL != "" && accessToken != "" && store.ValidateOutboundURL(cfg.UserInfoURL) == nil {
		if req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, cfg.UserInfoURL, nil); err == nil {
			req.Header.Set("Authorization", "Bearer "+accessToken)
			req.Header.Set("Accept", "application/json")
			if resp, err := store.OutboundHTTPClient().Do(req); err == nil {
				func() {
					defer func() { _ = resp.Body.Close() }()
					if resp.StatusCode < 300 {
						b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
						_ = json.Unmarshal(b, &claims)
					}
				}()
			}
		}
	}
	if len(claims) == 0 && idToken != "" {
		parts := strings.Split(idToken, ".")
		if len(parts) >= 2 {
			if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
				_ = json.Unmarshal(raw, &claims)
			}
		}
	}
	pickStr := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := claims[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	username := pickStr("preferred_username", "username", "userid", "email", "sub")
	if idx := strings.Index(username, "@"); idx > 0 {
		username = username[:idx]
	}
	displayName := pickStr("name", "nickname", "display_name", "en_name")
	roleClaim := strings.TrimSpace(cfg.RoleClaim)
	if roleClaim == "" {
		roleClaim = "groups"
	}
	claimGroups := extractClaimStringSlice(claims, roleClaim)
	return username, displayName, claimGroups
}

func extractClaimStringSlice(claims map[string]any, key string) []string {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return nil
	}
	out := make([]string, 0)
	switch v := raw.(type) {
	case string:
		for _, p := range strings.Split(v, ",") {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
	case []any:
		for _, item := range v {
			switch iv := item.(type) {
			case string:
				if s := strings.TrimSpace(iv); s != "" {
					out = append(out, s)
				}
			case map[string]any:
				for _, field := range []string{"name", "id", "code", "role"} {
					if s, ok := iv[field].(string); ok && strings.TrimSpace(s) != "" {
						out = append(out, strings.TrimSpace(s))
						break
					}
				}
			}
		}
	}
	return out
}

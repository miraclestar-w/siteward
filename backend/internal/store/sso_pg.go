package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"

	"dcim/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// ListPublicSSOProviders returns enabled SSO providers without secrets for rendering login buttons.
func (s *PGStore) ListPublicSSOProviders(ctx context.Context) ([]domain.SSOProviderPublic, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT provider, label, enabled
		FROM sso_providers
		WHERE enabled = true AND client_id <> '' AND authorize_url <> ''
		ORDER BY provider`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SSOProviderPublic, 0)
	for rows.Next() {
		var p domain.SSOProviderPublic
		if err := rows.Scan(&p.Provider, &p.Label, &p.Enabled); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListAdminSSOProviders returns all SSO provider configurations with client_secret redacted.
func (s *PGStore) ListAdminSSOProviders(ctx context.Context) ([]domain.SSOProviderConfig, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT provider, label, enabled, issuer_url, authorize_url, token_url, userinfo_url,
		       client_id, CASE WHEN client_secret <> '' THEN '***' ELSE '' END,
		       redirect_uri, scopes, default_role, auto_provision, updated_by, updated_at
		FROM sso_providers
		ORDER BY provider`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SSOProviderConfig, 0)
	for rows.Next() {
		var p domain.SSOProviderConfig
		if err := rows.Scan(
			&p.Provider, &p.Label, &p.Enabled, &p.IssuerURL, &p.AuthorizeURL, &p.TokenURL, &p.UserInfoURL,
			&p.ClientID, &p.ClientSecret, &p.RedirectURI, &p.Scopes, &p.DefaultRole, &p.AutoProvision,
			&p.UpdatedBy, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetSSOProviderRaw loads one provider including its unmasked client_secret for server-side OAuth token exchange.
func (s *PGStore) GetSSOProviderRaw(ctx context.Context, provider string) (*domain.SSOProviderConfig, error) {
	var p domain.SSOProviderConfig
	err := s.Pool.QueryRow(ctx, `
		SELECT provider, label, enabled, issuer_url, authorize_url, token_url, userinfo_url,
		       client_id, client_secret, redirect_uri, scopes, default_role, auto_provision, updated_by, updated_at
		FROM sso_providers
		WHERE provider = $1`, strings.ToLower(strings.TrimSpace(provider))).Scan(
		&p.Provider, &p.Label, &p.Enabled, &p.IssuerURL, &p.AuthorizeURL, &p.TokenURL, &p.UserInfoURL,
		&p.ClientID, &p.ClientSecret, &p.RedirectURI, &p.Scopes, &p.DefaultRole, &p.AutoProvision,
		&p.UpdatedBy, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SaveSSOProvider updates an SSO provider configuration while preserving client_secret when masked/blank.
func (s *PGStore) SaveSSOProvider(ctx context.Context, cfg *domain.SSOProviderConfig) error {
	prov := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if prov != "oidc" && prov != "wecom" && prov != "feishu" {
		return errors.New("unsupported sso provider")
	}
	role := strings.ToLower(strings.TrimSpace(cfg.DefaultRole))
	switch role {
	case "admin", "reviewer", "site_owner", "vendor", "viewer":
	default:
		role = "viewer"
	}
	secret := strings.TrimSpace(cfg.ClientSecret)
	preserveSecret := secret == "" || secret == "***"
	if preserveSecret {
		_, err := s.Pool.Exec(ctx, `
			UPDATE sso_providers
			SET label=$2, enabled=$3, issuer_url=$4, authorize_url=$5, token_url=$6, userinfo_url=$7,
			    client_id=$8, redirect_uri=$9, scopes=$10, default_role=$11, auto_provision=$12,
			    updated_by=$13, updated_at=now()
			WHERE provider=$1`,
			prov, strings.TrimSpace(cfg.Label), cfg.Enabled,
			strings.TrimSpace(cfg.IssuerURL), strings.TrimSpace(cfg.AuthorizeURL),
			strings.TrimSpace(cfg.TokenURL), strings.TrimSpace(cfg.UserInfoURL),
			strings.TrimSpace(cfg.ClientID), strings.TrimSpace(cfg.RedirectURI),
			strings.TrimSpace(cfg.Scopes), role, cfg.AutoProvision, cfg.UpdatedBy)
		return err
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE sso_providers
		SET label=$2, enabled=$3, issuer_url=$4, authorize_url=$5, token_url=$6, userinfo_url=$7,
		    client_id=$8, client_secret=$9, redirect_uri=$10, scopes=$11, default_role=$12, auto_provision=$13,
		    updated_by=$14, updated_at=now()
		WHERE provider=$1`,
		prov, strings.TrimSpace(cfg.Label), cfg.Enabled,
		strings.TrimSpace(cfg.IssuerURL), strings.TrimSpace(cfg.AuthorizeURL),
		strings.TrimSpace(cfg.TokenURL), strings.TrimSpace(cfg.UserInfoURL),
		strings.TrimSpace(cfg.ClientID), secret, strings.TrimSpace(cfg.RedirectURI),
		strings.TrimSpace(cfg.Scopes), role, cfg.AutoProvision, cfg.UpdatedBy)
	return err
}

// FindOrProvisionSSOUser resolves an existing active SiteWard account by username, or optionally auto-provisions one.
func (s *PGStore) FindOrProvisionSSOUser(ctx context.Context, username, displayName, defaultRole string, autoProvision bool) (*domain.User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return nil, errors.New("sso identity missing username")
	}
	if u, err := s.GetUserByUsername(ctx, username); err == nil {
		if !u.IsActive {
			return nil, errors.New("account is disabled")
		}
		return u, nil
	}
	if !autoProvision {
		return nil, errors.New("sso user does not exist and auto-provisioning is disabled")
	}
	if strings.TrimSpace(displayName) == "" {
		displayName = username
	}
	switch defaultRole {
	case "admin", "reviewer", "site_owner", "vendor", "viewer":
	default:
		defaultRole = "viewer"
	}
	var rnd [24]byte
	_, _ = rand.Read(rnd[:])
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(rnd[:])), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	var uid string
	err = s.Pool.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, display_name, role, is_active)
		VALUES ($1,$2,$3,$4,true)
		RETURNING id::text`, username, string(hash), displayName, defaultRole).Scan(&uid)
	if err != nil {
		return nil, err
	}
	return s.GetUserByUsername(ctx, username)
}

package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dcim/internal/domain"
	"github.com/jackc/pgx/v5"
)

const APITokenPrefix = "sw_pat_"

// GenerateAPITokenSecret creates a high-entropy 192-bit bearer token with sw_pat_ prefix,
// returning (plainToken, displayPrefix, sha256HexHash, err).
func GenerateAPITokenSecret() (string, string, string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate random api token: %w", err)
	}
	raw := APITokenPrefix + hex.EncodeToString(buf)
	prefix := raw[:len(APITokenPrefix)+8]
	return raw, prefix, HashAPIToken(raw), nil
}

// HashAPIToken returns the deterministic lowercase SHA-256 hex digest of a raw API token.
func HashAPIToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

// IsValidAPITokenRole validates allowed RBAC roles for scoped machine tokens.
func IsValidAPITokenRole(role string) bool {
	switch role {
	case "admin", "reviewer", "site_owner", "viewer":
		return true
	default:
		return false
	}
}

// CreateAPIToken mints and persists a new hashed API token and returns its one-time plain secret.
func (s *PGStore) CreateAPIToken(ctx context.Context, name, role string, siteScopes []string, expiresAt *time.Time, createdBy string) (*domain.APITokenCreateResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("token name is required")
	}
	if len(name) > 80 {
		name = name[:80]
	}
	if !IsValidAPITokenRole(role) {
		return nil, fmt.Errorf("invalid api token role: %s", role)
	}
	cleanedScopes := make([]string, 0, len(siteScopes))
	seen := make(map[string]bool, len(siteScopes))
	for _, sc := range siteScopes {
		sc = strings.TrimSpace(sc)
		if sc != "" && !seen[sc] {
			seen[sc] = true
			cleanedScopes = append(cleanedScopes, sc)
		}
	}
	scopesRaw, _ := json.Marshal(cleanedScopes)

	plain, prefix, hash, err := GenerateAPITokenSecret()
	if err != nil {
		return nil, err
	}

	var tok domain.APIToken
	var retScopes []byte
	err = s.Pool.QueryRow(ctx, `
		INSERT INTO api_tokens (name, token_prefix, token_hash, role, site_scopes, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7)
		RETURNING id::text, name, token_prefix, role, site_scopes, expires_at, last_used_at, revoked_at, created_by, created_at
	`, name, prefix, hash, role, string(scopesRaw), expiresAt, createdBy).Scan(
		&tok.ID, &tok.Name, &tok.TokenPrefix, &tok.Role, &retScopes,
		&tok.ExpiresAt, &tok.LastUsedAt, &tok.RevokedAt, &tok.CreatedBy, &tok.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	tok.SiteScopes = cleanedScopes
	return &domain.APITokenCreateResult{
		Token:      tok,
		PlainToken: plain,
	}, nil
}

// ListAPITokens returns all API tokens ordered newest-first (never exposing token_hash).
func (s *PGStore) ListAPITokens(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, name, token_prefix, role, site_scopes,
		       expires_at, last_used_at, revoked_at, created_by, created_at
		FROM api_tokens
		ORDER BY created_at DESC
		LIMIT 200
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.APIToken, 0, 16)
	for rows.Next() {
		var t domain.APIToken
		var scopesRaw []byte
		if err := rows.Scan(
			&t.ID, &t.Name, &t.TokenPrefix, &t.Role, &scopesRaw,
			&t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedBy, &t.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(scopesRaw, &t.SiteScopes)
		if t.SiteScopes == nil {
			t.SiteScopes = []string{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeAPIToken marks an API token revoked immediately.
func (s *PGStore) RevokeAPIToken(ctx context.Context, id string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE api_tokens
		SET revoked_at = COALESCE(revoked_at, NOW())
		WHERE id = $1::uuid
	`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// LookupActiveAPIToken resolves a raw sw_pat_ token to an active (non-revoked, non-expired) APIToken.
func (s *PGStore) LookupActiveAPIToken(ctx context.Context, rawToken string) (*domain.APIToken, error) {
	if !strings.HasPrefix(strings.TrimSpace(rawToken), APITokenPrefix) {
		return nil, nil
	}
	hash := HashAPIToken(rawToken)
	var t domain.APIToken
	var scopesRaw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, name, token_prefix, role, site_scopes,
		       expires_at, last_used_at, revoked_at, created_by, created_at
		FROM api_tokens
		WHERE token_hash = $1
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > NOW())
		LIMIT 1
	`, hash).Scan(
		&t.ID, &t.Name, &t.TokenPrefix, &t.Role, &scopesRaw,
		&t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedBy, &t.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	_ = json.Unmarshal(scopesRaw, &t.SiteScopes)
	if t.SiteScopes == nil {
		t.SiteScopes = []string{}
	}
	return &t, nil
}

// TouchAPITokenLastUsed updates last_used_at for audit visibility.
func (s *PGStore) TouchAPITokenLastUsed(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = NOW() WHERE id = $1::uuid`, id)
	return err
}

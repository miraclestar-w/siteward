-- 016_api_tokens.sql
-- Scoped Personal / Machine API Tokens (sw_pat_...) for OpenAPI 3.1 external integrations
-- (CMDB sync, CI/CD asset registration, automated audit exporters, Grafana/Zabbix scripts).

CREATE TABLE IF NOT EXISTS api_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT NOT NULL,
    token_prefix TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    role         TEXT NOT NULL DEFAULT 'viewer',
    site_scopes  JSONB NOT NULL DEFAULT '[]'::jsonb,
    expires_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_by   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_active_created
    ON api_tokens (created_at DESC)
    WHERE revoked_at IS NULL;

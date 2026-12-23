-- 013_enterprise_governance.sql
-- Enterprise governance enhancements:
-- 1. Webhook notification delivery audit log & retry tracking
-- 2. Backup execution audit & health tracking
-- 3. Enterprise SSO (OIDC / WeCom / Feishu) provider configurations

CREATE TABLE IF NOT EXISTS notification_deliveries (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel         TEXT NOT NULL CHECK (channel IN ('dingtalk', 'wecom', 'feishu')),
    webhook_target  TEXT NOT NULL DEFAULT '',
    title           TEXT NOT NULL,
    markdown        TEXT NOT NULL,
    severity        TEXT NOT NULL DEFAULT 'warning',
    status          TEXT NOT NULL CHECK (status IN ('sent', 'failed')),
    http_status     INT  NOT NULL DEFAULT 0,
    error_message   TEXT NOT NULL DEFAULT '',
    attempt_count   INT  NOT NULL DEFAULT 1,
    triggered_by    TEXT NOT NULL DEFAULT 'system',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_notification_deliveries_created ON notification_deliveries (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_status  ON notification_deliveries (status, created_at DESC);

CREATE TABLE IF NOT EXISTS backup_runs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    mode          TEXT NOT NULL DEFAULT 'manual_zip',
    encrypted     BOOLEAN NOT NULL DEFAULT false,
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    file_path     TEXT NOT NULL DEFAULT '',
    actor         TEXT NOT NULL DEFAULT 'system',
    status        TEXT NOT NULL DEFAULT 'success',
    error_message TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_backup_runs_created ON backup_runs (created_at DESC);

CREATE TABLE IF NOT EXISTS sso_providers (
    provider       TEXT PRIMARY KEY CHECK (provider IN ('oidc', 'wecom', 'feishu')),
    label          TEXT NOT NULL DEFAULT '',
    enabled        BOOLEAN NOT NULL DEFAULT false,
    issuer_url     TEXT NOT NULL DEFAULT '',
    authorize_url  TEXT NOT NULL DEFAULT '',
    token_url      TEXT NOT NULL DEFAULT '',
    userinfo_url   TEXT NOT NULL DEFAULT '',
    client_id      TEXT NOT NULL DEFAULT '',
    client_secret  TEXT NOT NULL DEFAULT '',
    redirect_uri   TEXT NOT NULL DEFAULT '',
    scopes         TEXT NOT NULL DEFAULT 'openid profile email',
    default_role   TEXT NOT NULL DEFAULT 'viewer' CHECK (default_role IN ('admin', 'reviewer', 'site_owner', 'vendor', 'viewer')),
    auto_provision BOOLEAN NOT NULL DEFAULT false,
    updated_by     TEXT NOT NULL DEFAULT '',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO sso_providers (provider, label, scopes) VALUES
    ('oidc',   '企业 OIDC 单点登录', 'openid profile email'),
    ('wecom',  '企业微信扫码登录',   'snsapi_base'),
    ('feishu', '飞书企业账号登录',   'contact:user.base:readonly')
ON CONFLICT (provider) DO NOTHING;

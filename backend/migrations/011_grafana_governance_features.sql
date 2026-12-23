-- 011_grafana_governance_features.sql
-- Grafana-inspired governance capabilities:
-- 1) Read-only frozen governance snapshots (shareable audit links)
-- 2) Silence-aware overdue rectification escalation policies

CREATE TABLE IF NOT EXISTS governance_snapshots (
    id           TEXT PRIMARY KEY,
    share_token  TEXT UNIQUE NOT NULL,
    title        TEXT NOT NULL,
    scope_city   TEXT NOT NULL DEFAULT '',
    window_days  INT  NOT NULL DEFAULT 30,
    created_by   TEXT NOT NULL DEFAULT 'system',
    expires_at   TIMESTAMPTZ,
    payload_json JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_governance_snapshots_created_at
    ON governance_snapshots (created_at DESC);

CREATE TABLE IF NOT EXISTS governance_escalation_policies (
    id                          TEXT PRIMARY KEY DEFAULT 'default',
    enabled                     BOOLEAN NOT NULL DEFAULT TRUE,
    l1_overdue_days             INT     NOT NULL DEFAULT 3,
    l2_overdue_days             INT     NOT NULL DEFAULT 7,
    l2_cc_role                  TEXT    NOT NULL DEFAULT 'regional_manager',
    respect_maintenance_silence BOOLEAN NOT NULL DEFAULT TRUE,
    updated_by                  TEXT    NOT NULL DEFAULT 'system',
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO governance_escalation_policies (
    id, enabled, l1_overdue_days, l2_overdue_days, l2_cc_role, respect_maintenance_silence, updated_by
) VALUES (
    'default', TRUE, 3, 7, 'regional_manager', TRUE, 'system'
) ON CONFLICT (id) DO NOTHING;

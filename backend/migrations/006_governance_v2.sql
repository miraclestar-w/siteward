-- Governance V2 Hardening & Workflow Closure:
-- 1. Schema migration tracking & monotonic business code sequences
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE SEQUENCE IF NOT EXISTS seq_inspection_code START WITH 1001;
CREATE SEQUENCE IF NOT EXISTS seq_rectification_code START WITH 1001;
CREATE SEQUENCE IF NOT EXISTS seq_incident_code START WITH 1001;
CREATE SEQUENCE IF NOT EXISTS seq_plan_code START WITH 1001;

-- 2. Add 'site' (职场) hierarchy level & renovation/acceptance metadata on locations
ALTER TABLE locations DROP CONSTRAINT IF EXISTS locations_type_check;
ALTER TABLE locations
    ADD CONSTRAINT locations_type_check
    CHECK (type IN ('city', 'building', 'site', 'floor', 'room'));

ALTER TABLE locations ADD COLUMN IF NOT EXISTS is_recently_renovated BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE locations ADD COLUMN IF NOT EXISTS renovation_date DATE;
ALTER TABLE locations ADD COLUMN IF NOT EXISTS site_event_type TEXT NOT NULL DEFAULT '';

-- 3. Rectification audit trail (every state transition preserved)
CREATE TABLE IF NOT EXISTS rectification_transitions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rectification_id UUID NOT NULL REFERENCES rectifications(id) ON DELETE CASCADE,
    from_status      TEXT NOT NULL,
    to_status        TEXT NOT NULL,
    actor            TEXT NOT NULL,
    notes            TEXT NOT NULL DEFAULT '',
    evidence_urls    JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_rect_trans_rect ON rectification_transitions (rectification_id, created_at ASC);

-- 4. Attachment scope binding (location + entity + vendor)
ALTER TABLE attachments ADD COLUMN IF NOT EXISTS location_id UUID REFERENCES locations(id) ON DELETE SET NULL;
ALTER TABLE attachments ADD COLUMN IF NOT EXISTS entity_type TEXT NOT NULL DEFAULT '';
ALTER TABLE attachments ADD COLUMN IF NOT EXISTS entity_id UUID;
ALTER TABLE attachments ADD COLUMN IF NOT EXISTS vendor_id UUID REFERENCES vendors(id) ON DELETE SET NULL;

-- 5. Immutable monthly report archive snapshots
CREATE TABLE IF NOT EXISTS monthly_report_snapshots (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    month        TEXT NOT NULL,
    version      INT NOT NULL DEFAULT 1,
    scope_key    TEXT NOT NULL DEFAULT 'global',
    generated_by TEXT NOT NULL,
    title        TEXT NOT NULL,
    markdown     TEXT NOT NULL,
    stats_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (month, scope_key, version)
);

-- 6. Auditable Monthly Inspection Plans (mandatory + seeded random sampling) & configurable risk weights
CREATE TABLE IF NOT EXISTS governance_settings (
    id           TEXT PRIMARY KEY DEFAULT 'default',
    risk_weights JSONB NOT NULL DEFAULT '{"overdue":25,"high_risk":15,"incident":8,"stale_90d":20,"stale_60d":10,"single_circuit":15,"renovated":18}'::jsonb,
    updated_by   TEXT NOT NULL DEFAULT 'system',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO governance_settings (id) VALUES ('default') ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS inspection_plans (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                TEXT UNIQUE NOT NULL,
    month               TEXT NOT NULL,
    target_coverage_pct DOUBLE PRECISION NOT NULL DEFAULT 40,
    random_seed         BIGINT NOT NULL,
    risk_weights        JSONB NOT NULL DEFAULT '{}'::jsonb,
    candidate_pool      JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_by          TEXT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS inspection_plan_items (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id          UUID NOT NULL REFERENCES inspection_plans(id) ON DELETE CASCADE,
    location_id      UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    site_name        TEXT NOT NULL,
    selection_reason TEXT NOT NULL, -- overdue | incident | renovated | single_circuit | random_sample
    risk_score       INT NOT NULL DEFAULT 0,
    inspection_id    UUID REFERENCES inspections(id) ON DELETE SET NULL
);

-- 7. Incident structured dimensions, Access audit archive & Edge collector machine token
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS zone_id UUID REFERENCES workplace_zones(id) ON DELETE SET NULL;
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS profile_id UUID REFERENCES device_profiles(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS access_audit_records (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id         UUID REFERENCES locations(id) ON DELETE SET NULL,
    audited_by          TEXT NOT NULL,
    total_badge_holders INT NOT NULL DEFAULT 0,
    total_departed      INT NOT NULL DEFAULT 0,
    violation_count     INT NOT NULL DEFAULT 0,
    violations_json     JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE collectors ADD COLUMN IF NOT EXISTS machine_token TEXT NOT NULL DEFAULT '';

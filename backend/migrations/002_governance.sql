-- Phase 1: Multi-City Workplace Infrastructure Governance Schema (PostgreSQL 16)
-- Builds seamlessly on top of 001_init.sql locations, racks, devices, interfaces, and events.

-- 1. Vendors & Service Providers (Carriers, UPS maintenance, Cabling, Access Control)
CREATE TABLE IF NOT EXISTS vendors (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code         TEXT UNIQUE NOT NULL,
    name         TEXT NOT NULL,
    service_type TEXT NOT NULL CHECK (service_type IN ('carrier', 'ups_power', 'network_hw', 'cabling', 'access_security', 'integrated')),
    contact_name TEXT NOT NULL DEFAULT '',
    contact_phone TEXT NOT NULL DEFAULT '',
    sla_hours    INT NOT NULL DEFAULT 4,
    attrs        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Extend users table for 5-role governance RBAC + optional vendor binding
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE role = 'operator')
       AND current_setting('siteward.legacy_operator_policy', true) IS DISTINCT FROM 'disable' THEN
        RAISE EXCEPTION 'legacy operator accounts found; confirm the role migration policy before retrying';
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS legacy_operator_migration (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    was_active BOOLEAN NOT NULL
);
INSERT INTO legacy_operator_migration (user_id, was_active)
SELECT id, is_active FROM users WHERE role = 'operator'
ON CONFLICT (user_id) DO NOTHING;
UPDATE users SET role = 'viewer', is_active = false WHERE role = 'operator';
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'reviewer', 'site_owner', 'vendor', 'viewer'));
ALTER TABLE users ADD COLUMN IF NOT EXISTS vendor_id UUID REFERENCES vendors(id) ON DELETE SET NULL;

-- Site-level RBAC scoping (empty scope for admin/reviewer means global access)
CREATE TABLE IF NOT EXISTS user_location_scopes (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, location_id)
);

-- 2. Circuits Ledger (Carrier lines, primary/backup, bandwidth, failover test)
CREATE TABLE IF NOT EXISTS circuits (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id           UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    vendor_id             UUID REFERENCES vendors(id) ON DELETE SET NULL,
    carrier               TEXT NOT NULL,
    circuit_code          TEXT NOT NULL,
    role                  TEXT NOT NULL CHECK (role IN ('primary', 'backup', 'dedicated')),
    bandwidth_mbps        INT NOT NULL DEFAULT 100,
    gateway_device_id     UUID REFERENCES devices(id) ON DELETE SET NULL,
    gateway_interface     TEXT NOT NULL DEFAULT '',
    contract_expire       DATE,
    last_failover_sec     DOUBLE PRECISION,
    last_failover_tested  TIMESTAMPTZ,
    status                TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'degraded', 'down', 'expired')),
    attrs                 JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (location_id, circuit_code)
);
CREATE INDEX IF NOT EXISTS idx_circuits_location ON circuits (location_id);

-- 3. Workplace Zones & UPS Protection Coverage Mapping
CREATE TABLE IF NOT EXISTS workplace_zones (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    workstation_count  INT NOT NULL DEFAULT 0,
    ups_device_id      UUID REFERENCES devices(id) ON DELETE SET NULL,
    target_runtime_min INT NOT NULL DEFAULT 30,
    actual_runtime_min INT,
    attrs              JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- 4. Versioned Checklist Templates (Acceptance / Spot-Check Standards)
CREATE TABLE IF NOT EXISTS checklist_templates (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        TEXT NOT NULL,
    name        TEXT NOT NULL,
    category    TEXT NOT NULL CHECK (category IN ('network', 'power', 'access', 'cabling', 'comprehensive')),
    version     INT NOT NULL DEFAULT 1,
    status      TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'archived')),
    description TEXT NOT NULL DEFAULT '',
    items       JSONB NOT NULL DEFAULT '[]'::jsonb, -- [{key, title, target, method, pass_criteria, require_photo, metric_unit}]
    created_by  TEXT NOT NULL DEFAULT 'admin',
    approved_by TEXT,
    approved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (code, version)
);

-- 5. Inspections (Monthly Spot-Checks & Site Acceptance Tasks)
CREATE TABLE IF NOT EXISTS inspections (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code              TEXT UNIQUE NOT NULL,
    location_id       UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    template_id       UUID NOT NULL REFERENCES checklist_templates(id),
    inspection_type   TEXT NOT NULL CHECK (inspection_type IN ('spot_check', 'acceptance', 'recheck')),
    schedule_reason   TEXT NOT NULL DEFAULT 'routine', -- risk_priority | recent_incident | overdue_rectification | random_sample | acceptance
    status            TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'in_progress', 'completed')),
    inspector         TEXT NOT NULL,
    scheduled_date    DATE NOT NULL DEFAULT CURRENT_DATE,
    completed_at      TIMESTAMPTZ,
    score_pct         DOUBLE PRECISION,
    summary           TEXT NOT NULL DEFAULT '',
    attrs             JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_inspections_location ON inspections (location_id, scheduled_date DESC);

CREATE TABLE IF NOT EXISTS inspection_items (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inspection_id  UUID NOT NULL REFERENCES inspections(id) ON DELETE CASCADE,
    item_key       TEXT NOT NULL,
    category       TEXT NOT NULL,
    title          TEXT NOT NULL,
    target         TEXT NOT NULL DEFAULT '',
    method         TEXT NOT NULL DEFAULT '',
    pass_criteria  TEXT NOT NULL DEFAULT '',
    require_photo  BOOLEAN NOT NULL DEFAULT false,
    result         TEXT NOT NULL DEFAULT 'pending' CHECK (result IN ('pending', 'pass', 'fail', 'na')),
    measured_value TEXT NOT NULL DEFAULT '',
    scanned_code   TEXT NOT NULL DEFAULT '',
    notes          TEXT NOT NULL DEFAULT '',
    photo_urls     JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (inspection_id, item_key)
);

-- 6. Rectifications (Closed-Loop Remediation & Re-Verification)
CREATE TABLE IF NOT EXISTS rectifications (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code               TEXT UNIQUE NOT NULL,
    location_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    inspection_id      UUID REFERENCES inspections(id) ON DELETE SET NULL,
    inspection_item_id UUID REFERENCES inspection_items(id) ON DELETE SET NULL,
    device_id          UUID REFERENCES devices(id) ON DELETE SET NULL,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    impact_scope       TEXT NOT NULL DEFAULT '',
    risk_level         TEXT NOT NULL CHECK (risk_level IN ('low', 'medium', 'high', 'critical')),
    owner_name         TEXT NOT NULL DEFAULT '',
    vendor_id          UUID REFERENCES vendors(id) ON DELETE SET NULL,
    due_date           DATE NOT NULL,
    verify_criteria    TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'submitted', 'verified', 'rejected')),
    fix_notes          TEXT NOT NULL DEFAULT '',
    fix_evidence_urls  JSONB NOT NULL DEFAULT '[]'::jsonb,
    submitted_by       TEXT,
    submitted_at       TIMESTAMPTZ,
    verified_by        TEXT,
    verified_at        TIMESTAMPTZ,
    verify_notes       TEXT NOT NULL DEFAULT '',
    escalated_to_hq    BOOLEAN NOT NULL DEFAULT false,
    created_by         TEXT NOT NULL DEFAULT 'admin',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_rectifications_loc_status ON rectifications (location_id, status, due_date);
CREATE INDEX IF NOT EXISTS idx_rectifications_vendor ON rectifications (vendor_id, status);

-- 7. Incidents (Postmortem & Cross-Workplace Similar-Cause Search)
CREATE TABLE IF NOT EXISTS incidents (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                  TEXT UNIQUE NOT NULL,
    location_id           UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    device_id             UUID REFERENCES devices(id) ON DELETE SET NULL,
    circuit_id            UUID REFERENCES circuits(id) ON DELETE SET NULL,
    vendor_id             UUID REFERENCES vendors(id) ON DELETE SET NULL,
    related_event_id      BIGINT REFERENCES events(id) ON DELETE SET NULL,
    title                 TEXT NOT NULL,
    severity              TEXT NOT NULL CHECK (severity IN ('p1', 'p2', 'p3', 'p4')),
    category              TEXT NOT NULL CHECK (category IN ('circuit_outage', 'ups_power', 'switch_hw', 'access_control', 'cabling', 'env_leak_temp')),
    carrier               TEXT NOT NULL DEFAULT '',
    device_model          TEXT NOT NULL DEFAULT '',
    affected_workstations INT NOT NULL DEFAULT 0,
    started_at            TIMESTAMPTZ NOT NULL,
    recovered_at          TIMESTAMPTZ,
    downtime_minutes      INT NOT NULL DEFAULT 0,
    root_cause            TEXT NOT NULL DEFAULT '',
    action_items          TEXT NOT NULL DEFAULT '',
    hq_coordination_note  TEXT NOT NULL DEFAULT '',
    created_by            TEXT NOT NULL DEFAULT 'admin',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_incidents_search ON incidents (category, carrier, device_model, started_at DESC);

-- 8. Evidence Attachments (Inspection Photos & Access Audit Files)
CREATE TABLE IF NOT EXISTS attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    file_name    TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes   BIGINT NOT NULL,
    storage_path TEXT NOT NULL,
    uploaded_by  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

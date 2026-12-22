-- Phase 2/3 & Operational Enhancements:
-- Shanghai TZ standardization, DingTalk user phones, ISP on_anomaly, 95th peak billing,
-- Sync job watermarks, Event dedup & maintenance windows, Monthly event archival,
-- Cables & Patch panels, A/B power redundancy, ltree location paths, Peripheral printers.

-- 1. User self-service DingTalk notification phone + global alert routing rules
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_phone TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS alert_rules_config (
    id                TEXT PRIMARY KEY DEFAULT 'default',
    dingtalk_webhook  TEXT NOT NULL DEFAULT '',
    dingtalk_enabled  BOOLEAN NOT NULL DEFAULT false,
    throttle_minutes  INT NOT NULL DEFAULT 15,
    notify_on_recover BOOLEAN NOT NULL DEFAULT true,
    updated_by        TEXT NOT NULL DEFAULT 'system',
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO alert_rules_config (id) VALUES ('default') ON CONFLICT (id) DO NOTHING;

-- 2. ISP Minute Summaries (on_anomaly retains raw second-level probe samples only on loss/latency/jitter spikes)
CREATE TABLE IF NOT EXISTS isp_minute_summaries (
    id             BIGSERIAL PRIMARY KEY,
    location_id    UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    circuit_id     UUID REFERENCES circuits(id) ON DELETE SET NULL,
    target         TEXT NOT NULL,
    bucket_minute  TIMESTAMPTZ NOT NULL,
    avg_latency_ms DOUBLE PRECISION NOT NULL,
    max_latency_ms DOUBLE PRECISION NOT NULL,
    jitter_std_ms  DOUBLE PRECISION NOT NULL,
    loss_pct       DOUBLE PRECISION NOT NULL,
    is_anomaly     BOOLEAN NOT NULL DEFAULT false,
    raw_samples    JSONB NOT NULL DEFAULT '[]'::jsonb,
    UNIQUE (location_id, target, bucket_minute)
);
CREATE INDEX IF NOT EXISTS idx_isp_minute_loc ON isp_minute_summaries (location_id, bucket_minute DESC);

-- 3. Circuit 95th Percentile Billing Reports (Raw vs 95th-trimmed Mbps)
CREATE TABLE IF NOT EXISTS circuit_peak95_reports (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    circuit_id     UUID NOT NULL REFERENCES circuits(id) ON DELETE CASCADE,
    month          TEXT NOT NULL,
    raw_peak_mbps  DOUBLE PRECISION NOT NULL,
    peak95_mbps    DOUBLE PRECISION NOT NULL,
    committed_mbps INT NOT NULL DEFAULT 0,
    utilization_pct DOUBLE PRECISION NOT NULL DEFAULT 0,
    sample_count   INT NOT NULL DEFAULT 0,
    calculated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (circuit_id, month)
);

-- 4. External Sync & Collector Job Watermarks (success / partial / failed)
CREATE TABLE IF NOT EXISTS sync_job_runs (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_key                TEXT NOT NULL,
    source                 TEXT NOT NULL,
    status                 TEXT NOT NULL CHECK (status IN ('success', 'partial', 'failed')),
    records_ok             INT NOT NULL DEFAULT 0,
    records_failed         INT NOT NULL DEFAULT 0,
    watermark_ts           TIMESTAMPTZ,
    last_success_watermark TIMESTAMPTZ,
    message                TEXT NOT NULL DEFAULT '',
    started_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at            TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_sync_job_runs_key ON sync_job_runs (job_key, started_at DESC);

-- 5. Event Engine: Dedup key, occurrences, suppression flag, Maintenance Windows, & Archive partition table
ALTER TABLE events ADD COLUMN IF NOT EXISTS dedup_key TEXT NOT NULL DEFAULT '';
ALTER TABLE events ADD COLUMN IF NOT EXISTS hit_count INT NOT NULL DEFAULT 1;
ALTER TABLE events ADD COLUMN IF NOT EXISTS suppressed BOOLEAN NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS idx_events_dedup_open ON events (dedup_key) WHERE resolved_at IS NULL AND dedup_key <> '';

CREATE TABLE IF NOT EXISTS events_archive (LIKE events INCLUDING DEFAULTS);
CREATE INDEX IF NOT EXISTS idx_events_archive_month ON events_archive (occurred_at DESC);

CREATE TABLE IF NOT EXISTS maintenance_windows (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id UUID REFERENCES locations(id) ON DELETE CASCADE,
    device_id   UUID REFERENCES devices(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    start_at    TIMESTAMPTZ NOT NULL,
    end_at      TIMESTAMPTZ NOT NULL,
    created_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 6. Physical Cables, Patch Panels (front/rear), and A/B Redundant Power Feeds
CREATE TABLE IF NOT EXISTS cables (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    label             TEXT NOT NULL,
    cable_type        TEXT NOT NULL CHECK (cable_type IN ('cat6a', 'fiber_sm', 'fiber_mm', 'power_ac', 'dac')),
    color             TEXT NOT NULL DEFAULT '#38bdf8',
    a_device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    a_port_name       TEXT NOT NULL,
    b_device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    b_port_name       TEXT NOT NULL,
    length_m          DOUBLE PRECISION,
    verified_in_field BOOLEAN NOT NULL DEFAULT false,
    notes             TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS patch_ports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    port_name       TEXT NOT NULL,
    face            TEXT NOT NULL CHECK (face IN ('front', 'rear')),
    peer_port_label TEXT NOT NULL DEFAULT '',
    cable_label     TEXT NOT NULL DEFAULT '',
    UNIQUE (device_id, face, port_name)
);

CREATE TABLE IF NOT EXISTS power_feeds (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    feed_slot       TEXT NOT NULL CHECK (feed_slot IN ('A', 'B')),
    upstream_ups_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    upstream_pdu_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    circuit_breaker TEXT NOT NULL DEFAULT '',
    UNIQUE (device_id, feed_slot)
);

-- 7. Hierarchical ltree path indexing on locations + Workplace Peripheral Printers
CREATE EXTENSION IF NOT EXISTS ltree;
ALTER TABLE locations ADD COLUMN IF NOT EXISTS path_ltree ltree;
CREATE INDEX IF NOT EXISTS idx_locations_ltree ON locations USING GIST (path_ltree);

CREATE TABLE IF NOT EXISTS peripheral_printers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id         UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    model               TEXT NOT NULL DEFAULT '',
    ip_address          TEXT NOT NULL DEFAULT '',
    fault_count_30d     INT NOT NULL DEFAULT 0,
    jam_count_30d       INT NOT NULL DEFAULT 0,
    offline_minutes_30d INT NOT NULL DEFAULT 0,
    availability_pct    DOUBLE PRECISION NOT NULL DEFAULT 100.0,
    status              TEXT NOT NULL DEFAULT 'online' CHECK (status IN ('online', 'warning', 'offline')),
    last_checked_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

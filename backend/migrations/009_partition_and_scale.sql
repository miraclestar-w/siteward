-- 009_partition_and_scale.sql
-- PostgreSQL 16 declarative range partitioning for archive tables & multi-device scale maintenance

DO $$
DECLARE
    rk CHAR;
BEGIN
    SELECT relkind INTO rk FROM pg_class WHERE oid = 'events_archive'::regclass;
    IF rk = 'r' THEN
        ALTER TABLE events_archive RENAME TO events_archive_legacy;
    END IF;
EXCEPTION WHEN undefined_table THEN
    NULL;
END $$;

CREATE TABLE IF NOT EXISTS events_archive (
    id            BIGINT NOT NULL,
    occurred_at   TIMESTAMPTZ NOT NULL,
    resolved_at   TIMESTAMPTZ,
    location_id   UUID,
    device_id     UUID,
    device_name   TEXT NOT NULL DEFAULT '',
    interface_id  UUID,
    if_name       TEXT NOT NULL DEFAULT '',
    event_type    TEXT NOT NULL,
    severity      TEXT NOT NULL,
    source        TEXT NOT NULL,
    summary       TEXT NOT NULL,
    detail        JSONB NOT NULL DEFAULT '{}'::jsonb,
    acked_by      TEXT,
    acked_at      TIMESTAMPTZ,
    notified_at   TIMESTAMPTZ,
    dedup_key     TEXT NOT NULL DEFAULT '',
    hit_count     INT NOT NULL DEFAULT 1,
    suppressed    BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE INDEX IF NOT EXISTS idx_events_archive_part_occurred ON events_archive (occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_archive_part_loc ON events_archive (location_id, occurred_at DESC);

CREATE TABLE IF NOT EXISTS audit_logs_archive (
    id          BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    actor       TEXT NOT NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    diff        JSONB NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE INDEX IF NOT EXISTS idx_audit_archive_occurred ON audit_logs_archive (occurred_at DESC);

CREATE TABLE IF NOT EXISTS events_archive_default PARTITION OF events_archive DEFAULT;
CREATE TABLE IF NOT EXISTS audit_logs_archive_default PARTITION OF audit_logs_archive DEFAULT;

CREATE OR REPLACE FUNCTION ensure_monthly_partitions(months_ahead INT DEFAULT 3)
RETURNS INT
LANGUAGE plpgsql
SET timezone TO 'Asia/Shanghai'
AS $$
DECLARE
    i INT := -1;
    m_start TIMESTAMPTZ;
    m_end TIMESTAMPTZ;
    suffix TEXT;
    created_cnt INT := 0;
BEGIN
    WHILE i <= months_ahead LOOP
        m_start := date_trunc('month', now() AT TIME ZONE 'Asia/Shanghai') + make_interval(months => i);
        m_end := m_start + interval '1 month';
        suffix := to_char(m_start, 'YYYY_MM');

        IF to_regclass('events_archive_' || suffix) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE IF NOT EXISTS %I PARTITION OF events_archive FOR VALUES FROM (%L) TO (%L)',
                'events_archive_' || suffix, m_start AT TIME ZONE 'Asia/Shanghai', m_end AT TIME ZONE 'Asia/Shanghai'
            );
            created_cnt := created_cnt + 1;
        END IF;

        IF to_regclass('audit_logs_archive_' || suffix) IS NULL THEN
            EXECUTE format(
                'CREATE TABLE IF NOT EXISTS %I PARTITION OF audit_logs_archive FOR VALUES FROM (%L) TO (%L)',
                'audit_logs_archive_' || suffix, m_start AT TIME ZONE 'Asia/Shanghai', m_end AT TIME ZONE 'Asia/Shanghai'
            );
            created_cnt := created_cnt + 1;
        END IF;

        i := i + 1;
    END LOOP;
    RETURN created_cnt;
END;
$$;

SELECT ensure_monthly_partitions(3);

DO $$
BEGIN
    IF to_regclass('events_archive_legacy') IS NOT NULL THEN
        INSERT INTO events_archive (
            id, occurred_at, resolved_at, location_id, device_id, device_name,
            interface_id, if_name, event_type, severity, source, summary,
            detail, acked_by, acked_at, notified_at, dedup_key, hit_count, suppressed
        )
        SELECT
            id, occurred_at, resolved_at, location_id, device_id, COALESCE(device_name, ''),
            interface_id, COALESCE(if_name, ''), event_type, severity, source, summary,
            COALESCE(detail, '{}'::jsonb), acked_by, acked_at, notified_at,
            COALESCE(dedup_key, ''), COALESCE(hit_count, 1), COALESCE(suppressed, false)
        FROM events_archive_legacy
        ON CONFLICT (id, occurred_at) DO NOTHING;
        DROP TABLE events_archive_legacy;
    END IF;
END $$;

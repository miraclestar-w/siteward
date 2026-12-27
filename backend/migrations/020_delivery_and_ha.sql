CREATE TABLE IF NOT EXISTS ws_ticket_leases (
    digest BYTEA PRIMARY KEY,
    claims JSONB NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS ws_ticket_expiry ON ws_ticket_leases (expires_at);
CREATE TABLE IF NOT EXISTS event_delivery_leases (
    event_id BIGINT PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
    attempt UUID NOT NULL DEFAULT gen_random_uuid(),
    retry_at TIMESTAMPTZ NOT NULL
);
ALTER FUNCTION ensure_monthly_partitions(integer) SET timezone TO 'Asia/Shanghai';
UPDATE rectifications SET verified_at = NULL WHERE status <> 'verified' AND verified_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS incidents_event_ref ON incidents (related_event_id) WHERE related_event_id IS NOT NULL;

CREATE OR REPLACE FUNCTION ingest_site_event(payload jsonb, hits integer)
RETURNS SETOF events LANGUAGE plpgsql AS $$
DECLARE
    incoming events;
    saved events;
    fault text;
BEGIN
    incoming := jsonb_populate_record(NULL::events, payload);
    incoming.if_name := COALESCE(incoming.if_name,'');
    incoming.device_name := COALESCE(incoming.device_name,'');
    incoming.dedup_key := COALESCE(NULLIF(incoming.dedup_key,''),
        concat(incoming.event_type,':',incoming.device_id,':',COALESCE(incoming.interface_id::text,incoming.if_name)));
    incoming.occurred_at := COALESCE(NULLIF(incoming.occurred_at,'0001-01-01 00:00:00+00'::timestamptz),now());
    incoming.detail := COALESCE(NULLIF(incoming.detail,'null'::jsonb),'{}'::jsonb);
    PERFORM pg_advisory_xact_lock(hashtextextended(COALESCE(incoming.device_id::text,incoming.dedup_key), 42));
    fault := CASE incoming.event_type WHEN 'link_up' THEN 'link_down' WHEN 'water_dry' THEN 'water_leak'
        WHEN 'ups_online' THEN 'ups_on_battery' WHEN 'temp_normal' THEN 'high_temp' END;
    IF fault IS NOT NULL AND incoming.device_id IS NOT NULL THEN
        UPDATE events SET resolved_at=now() WHERE resolved_at IS NULL AND device_id=incoming.device_id
          AND event_type=fault AND (fault <> 'link_down' OR
            CASE WHEN interface_id IS NOT NULL AND incoming.interface_id IS NOT NULL THEN interface_id=incoming.interface_id
            ELSE incoming.if_name<>'' AND if_name=incoming.if_name END);
    END IF;
    incoming.suppressed := EXISTS (SELECT 1 FROM maintenance_windows WHERE now()>=start_at AND now()<end_at
        AND ((location_id IS NULL AND device_id IS NULL) OR location_id=incoming.location_id OR device_id=incoming.device_id));
    IF incoming.severity <> 'info' THEN
        UPDATE events AS target SET hit_count=target.hit_count+greatest(1,hits),summary=incoming.summary,
          detail=incoming.detail, occurred_at=incoming.occurred_at, suppressed=incoming.suppressed,
          severity=CASE WHEN target.severity='critical' THEN target.severity ELSE incoming.severity END,
          notified_at=CASE WHEN target.severity<>'critical' AND incoming.severity='critical' THEN NULL ELSE target.notified_at END
        WHERE target.id=(SELECT prior.id FROM events prior WHERE prior.dedup_key=incoming.dedup_key AND prior.resolved_at IS NULL AND prior.severity<>'info' ORDER BY prior.occurred_at DESC LIMIT 1)
        RETURNING target.* INTO saved;
        IF FOUND THEN RETURN NEXT saved; RETURN; END IF;
    END IF;
    INSERT INTO events (occurred_at,location_id,device_id,device_name,interface_id,if_name,event_type,severity,source,summary,detail,dedup_key,hit_count,suppressed)
    VALUES (incoming.occurred_at,incoming.location_id,incoming.device_id,incoming.device_name,incoming.interface_id,incoming.if_name,incoming.event_type,incoming.severity,incoming.source,incoming.summary,incoming.detail,incoming.dedup_key,greatest(1,hits),incoming.suppressed)
    RETURNING * INTO saved;
    RETURN NEXT saved;
END;
$$;

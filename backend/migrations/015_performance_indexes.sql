-- 015_performance_indexes.sql
-- Composite & foreign-key indexes for hot governance, rack/asset, cable, attachment, and audit-log queries.

CREATE INDEX IF NOT EXISTS idx_devices_rack_u
    ON devices (rack_id, u_position DESC) WHERE rack_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cables_a_device
    ON cables (a_device_id);

CREATE INDEX IF NOT EXISTS idx_cables_b_device
    ON cables (b_device_id);

CREATE INDEX IF NOT EXISTS idx_patch_ports_device
    ON patch_ports (device_id);

CREATE INDEX IF NOT EXISTS idx_power_feeds_device
    ON power_feeds (device_id);

CREATE INDEX IF NOT EXISTS idx_inspections_status_date
    ON inspections (status, scheduled_date DESC);

CREATE INDEX IF NOT EXISTS idx_rectifications_inspection
    ON rectifications (inspection_id) WHERE inspection_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_incidents_location_time
    ON incidents (location_id, started_at DESC);

CREATE INDEX IF NOT EXISTS idx_attachments_entity
    ON attachments (entity_type, entity_id, created_at DESC) WHERE entity_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_audit_logs_actor_time
    ON audit_logs (actor, occurred_at DESC);

CREATE INDEX IF NOT EXISTS idx_audit_logs_action_time
    ON audit_logs (action, occurred_at DESC);

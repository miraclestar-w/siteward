-- DCIM Infrastructure Visualization Platform — Core Schema (PostgreSQL 16)
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Spatial Hierarchy Tree: city -> building -> floor -> room
CREATE TABLE IF NOT EXISTS locations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id     UUID REFERENCES locations(id) ON DELETE CASCADE,
    type          TEXT NOT NULL CHECK (type IN ('city', 'building', 'floor', 'room')),
    code          TEXT UNIQUE NOT NULL,
    name          TEXT NOT NULL,
    geo_lat       DOUBLE PRECISION,
    geo_lng       DOUBLE PRECISION,
    floorplan_cfg JSONB NOT NULL DEFAULT '{}'::jsonb,
    attrs         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2. Edge Collectors (HA active/standby per room)
CREATE TABLE IF NOT EXISTS collectors (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id    UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    code           TEXT UNIQUE NOT NULL,
    name           TEXT NOT NULL,
    mode           TEXT NOT NULL CHECK (mode IN ('edge_telegraf', 'simulator', 'central')),
    ha_role        TEXT NOT NULL DEFAULT 'primary' CHECK (ha_role IN ('primary', 'standby')),
    status         TEXT NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'offline', 'degraded')),
    version        TEXT DEFAULT '1.0.0',
    last_heartbeat TIMESTAMPTZ NOT NULL DEFAULT now(),
    config_hash    TEXT DEFAULT '',
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- 3. Racks (2D layout + reserved 3D pos_z & rotation_deg)
CREATE TABLE IF NOT EXISTS racks (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    code           TEXT NOT NULL,
    name           TEXT NOT NULL,
    u_height       INT NOT NULL DEFAULT 42,
    width_mm       INT NOT NULL DEFAULT 600,
    depth_mm       INT NOT NULL DEFAULT 1000,
    rated_power_w  INT NOT NULL DEFAULT 5000,
    pos_x          DOUBLE PRECISION NOT NULL DEFAULT 0,
    pos_y          DOUBLE PRECISION NOT NULL DEFAULT 0,
    pos_z          DOUBLE PRECISION NOT NULL DEFAULT 0,
    rotation_deg   DOUBLE PRECISION NOT NULL DEFAULT 0,
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (room_id, code)
);

-- 4. Declarative Device Profiles (synced from catalog/profiles/*.yaml)
CREATE TABLE IF NOT EXISTS device_profiles (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             TEXT UNIQUE NOT NULL,
    category         TEXT NOT NULL CHECK (category IN ('switch', 'router', 'firewall', 'server', 'ups', 'pdu', 'temp_humi', 'water_leak', 'io_module', 'gateway')),
    vendor           TEXT NOT NULL,
    model            TEXT NOT NULL,
    u_size           NUMERIC(3,1) NOT NULL DEFAULT 1,
    is_full_depth    BOOLEAN NOT NULL DEFAULT false,
    rated_power_w    INT NOT NULL DEFAULT 0,
    specs            JSONB NOT NULL DEFAULT '{}'::jsonb,
    front_image_url  TEXT DEFAULT '',
    rear_image_url   TEXT DEFAULT '',
    port_layout      JSONB NOT NULL DEFAULT '[]'::jsonb,
    collect_template JSONB NOT NULL DEFAULT '{}'::jsonb,
    custom_schema    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 5. Device Instances (Rack devices + Room environmental sensors)
CREATE TABLE IF NOT EXISTS devices (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id        UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    rack_id        UUID REFERENCES racks(id) ON DELETE SET NULL,
    u_position     INT,
    mount_face     TEXT NOT NULL DEFAULT 'front' CHECK (mount_face IN ('front', 'rear', 'side', 'room')),
    room_pos_x     DOUBLE PRECISION DEFAULT 0,
    room_pos_y     DOUBLE PRECISION DEFAULT 0,
    profile_id     UUID NOT NULL REFERENCES device_profiles(id),
    collector_id   UUID REFERENCES collectors(id) ON DELETE SET NULL,
    name           TEXT NOT NULL,
    asset_tag      TEXT DEFAULT '',
    serial_number  TEXT DEFAULT '',
    mgmt_ip        TEXT DEFAULT '',
    protocol_cfg   JSONB NOT NULL DEFAULT '{}'::jsonb,
    status         TEXT NOT NULL DEFAULT 'online' CHECK (status IN ('online', 'warning', 'critical', 'offline', 'maintenance', 'unknown')),
    version        INT NOT NULL DEFAULT 1,
    attrs          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_devices_room ON devices (room_id);
CREATE INDEX IF NOT EXISTS idx_devices_rack ON devices (rack_id);

-- 6. Interfaces & Physical Links (Network + Power + Sensor IO)
CREATE TABLE IF NOT EXISTS interfaces (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id         UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    name              TEXT NOT NULL,
    if_index          INT DEFAULT 0,
    port_category     TEXT NOT NULL CHECK (port_category IN ('ethernet', 'sfp', 'sfp_plus', 'sfp28', 'qsfp28', 'mgmt', 'console', 'power_in', 'power_out', 'sensor_io')),
    speed_mbps        INT NOT NULL DEFAULT 0,
    admin_status      TEXT NOT NULL DEFAULT 'up',
    oper_status       TEXT NOT NULL DEFAULT 'up',
    mac_address       TEXT DEFAULT '',
    ip_addresses      JSONB NOT NULL DEFAULT '[]'::jsonb,
    vlan_info         JSONB NOT NULL DEFAULT '{}'::jsonb,
    description       TEXT NOT NULL DEFAULT '',
    peer_interface_id UUID REFERENCES interfaces(id) ON DELETE SET NULL,
    peer_label        TEXT NOT NULL DEFAULT '',
    cable_type        TEXT DEFAULT '',
    cable_color       TEXT DEFAULT '',
    attrs             JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (device_id, name)
);
CREATE INDEX IF NOT EXISTS idx_interfaces_device ON interfaces (device_id);

-- 7. Discrete Fluctuation & Alarm Events
CREATE TABLE IF NOT EXISTS events (
    id            BIGSERIAL PRIMARY KEY,
    occurred_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at   TIMESTAMPTZ,
    location_id   UUID REFERENCES locations(id) ON DELETE SET NULL,
    device_id     UUID REFERENCES devices(id) ON DELETE SET NULL,
    device_name   TEXT NOT NULL DEFAULT '',
    interface_id  UUID REFERENCES interfaces(id) ON DELETE SET NULL,
    if_name       TEXT NOT NULL DEFAULT '',
    event_type    TEXT NOT NULL,
    severity      TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'critical')),
    source        TEXT NOT NULL,
    summary       TEXT NOT NULL,
    detail        JSONB NOT NULL DEFAULT '{}'::jsonb,
    acked_by      TEXT,
    acked_at      TIMESTAMPTZ,
    notified_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_events_occurred ON events (occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_device_time ON events (device_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_interface_time ON events (interface_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_location_time ON events (location_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_active_open ON events (severity, occurred_at DESC) WHERE resolved_at IS NULL;

-- 8. Read-only Config Snapshots (Oxidized / Git compatible)
CREATE TABLE IF NOT EXISTS config_snapshots (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id    UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    version_ref  TEXT NOT NULL,
    captured_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    source       TEXT NOT NULL DEFAULT 'oxidized',
    checksum     TEXT NOT NULL,
    content      TEXT NOT NULL,
    diff_summary TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_config_device_time ON config_snapshots (device_id, captured_at DESC);

-- 9. Users & RBAC (Single-tenant internal team)
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'viewer')),
    is_active     BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 10. Multi-Node HA: Cluster Nodes Registry
CREATE TABLE IF NOT EXISTS cluster_nodes (
    node_id         TEXT PRIMARY KEY,
    advertise_url   TEXT NOT NULL,
    role            TEXT NOT NULL DEFAULT 'follower' CHECK (role IN ('leader', 'follower')),
    status          TEXT NOT NULL DEFAULT 'healthy' CHECK (status IN ('healthy', 'degraded', 'unreachable')),
    version         TEXT NOT NULL DEFAULT '1.0.0',
    started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_heartbeat  TIMESTAMPTZ NOT NULL DEFAULT now(),
    pg_ok           BOOLEAN NOT NULL DEFAULT true,
    vm_ok           BOOLEAN NOT NULL DEFAULT true,
    nats_ok         BOOLEAN NOT NULL DEFAULT true,
    goroutines      INT NOT NULL DEFAULT 0,
    mem_alloc_mb    DOUBLE PRECISION NOT NULL DEFAULT 0,
    attrs           JSONB NOT NULL DEFAULT '{}'::jsonb
);

-- 11. Multi-Node HA: Mutual Peer Health Check Matrix
CREATE TABLE IF NOT EXISTS cluster_peer_checks (
    from_node      TEXT NOT NULL,
    to_node        TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('healthy', 'degraded', 'unreachable')),
    rtt_ms         DOUBLE PRECISION NOT NULL DEFAULT 0,
    clock_skew_ms  DOUBLE PRECISION NOT NULL DEFAULT 0,
    fail_streak    INT NOT NULL DEFAULT 0,
    error_message  TEXT DEFAULT '',
    checked_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (from_node, to_node)
);

-- 12. Multi-Node HA: Distributed Leader Lease Lock
CREATE TABLE IF NOT EXISTS cluster_leases (
    lease_key      TEXT PRIMARY KEY,
    holder_node_id TEXT NOT NULL,
    acquired_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at     TIMESTAMPTZ NOT NULL,
    term           BIGINT NOT NULL DEFAULT 1
);

-- 13. Shared Simulator Drill Flags (Multi-node HA safe; Leader reads & executes)
CREATE TABLE IF NOT EXISTS simulator_state (
    state_key   TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL DEFAULT false,
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 14. Audit Log for Asset Mutations
CREATE TABLE IF NOT EXISTS audit_logs (
    id          BIGSERIAL PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor       TEXT NOT NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    diff        JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_audit_occurred ON audit_logs (occurred_at DESC);

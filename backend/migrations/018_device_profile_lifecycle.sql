-- Device Profile Lifecycle, Physical Governance Attributes & Rack Accessory Categories
ALTER TABLE device_profiles DROP CONSTRAINT IF EXISTS device_profiles_category_check;
ALTER TABLE device_profiles
    ADD CONSTRAINT device_profiles_category_check
    CHECK (category IN (
        'switch', 'router', 'firewall', 'server', 'storage', 'ups', 'ups_battery', 'pdu',
        'patch_panel', 'cable_manager', 'blank_panel', 'shelf', 'kvm',
        'temp_humi', 'water_leak', 'io_module', 'gateway',
        'access_control', 'camera', 'nvr', 'ap', 'ac', 'odf'
    ));

ALTER TABLE device_profiles
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'builtin',
    ADD COLUMN IF NOT EXISTS is_customized BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS weight_kg NUMERIC(6,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS airflow TEXT NOT NULL DEFAULT 'front_to_rear',
    ADD COLUMN IF NOT EXISTS power_inputs INT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS eos_date DATE,
    ADD COLUMN IF NOT EXISTS eol_date DATE,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE device_profiles DROP CONSTRAINT IF EXISTS device_profiles_source_check;
ALTER TABLE device_profiles
    ADD CONSTRAINT device_profiles_source_check
    CHECK (source IN ('builtin', 'custom', 'netbox'));

ALTER TABLE device_profiles DROP CONSTRAINT IF EXISTS device_profiles_airflow_check;
ALTER TABLE device_profiles
    ADD CONSTRAINT device_profiles_airflow_check
    CHECK (airflow IN ('front_to_rear', 'rear_to_front', 'side', 'passive', ''));

CREATE INDEX IF NOT EXISTS idx_device_profiles_source_archived
    ON device_profiles (source, is_archived);

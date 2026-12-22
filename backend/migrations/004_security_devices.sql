-- Extend device_profiles category constraint for Access Control & CCTV Surveillance (NVR / Cameras)
-- Keep superset compatible with 005_infra_ap_ac_odf_ups_bat.sql so repeated startup runs stay idempotent.
ALTER TABLE device_profiles DROP CONSTRAINT IF EXISTS device_profiles_category_check;
ALTER TABLE device_profiles
    ADD CONSTRAINT device_profiles_category_check
    CHECK (category IN (
        'switch', 'router', 'firewall', 'server', 'ups', 'ups_battery', 'pdu',
        'temp_humi', 'water_leak', 'io_module', 'gateway',
        'access_control', 'camera', 'nvr', 'ap', 'ac', 'odf'
    ));

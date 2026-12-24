-- Wave 2: Device Profile Form Factor (rack/tower/floor_cabinet/wall_ceiling/desktop) & Rack Max Load Weight (kg)
-- Safe idempotent migration

ALTER TABLE device_profiles
    ADD COLUMN IF NOT EXISTS form_factor TEXT NOT NULL DEFAULT 'rack';

ALTER TABLE device_profiles DROP CONSTRAINT IF EXISTS device_profiles_form_factor_check;
ALTER TABLE device_profiles ADD CONSTRAINT device_profiles_form_factor_check
    CHECK (form_factor IN ('rack', 'tower', 'floor_cabinet', 'wall_ceiling', 'desktop'));

-- Backfill sensible form_factor for existing 0U profiles
UPDATE device_profiles
SET form_factor = CASE
    WHEN u_size = 0 AND category IN ('ap', 'camera', 'access_control', 'temp_humi', 'water_leak', 'ac') THEN 'wall_ceiling'
    WHEN u_size = 0 AND category IN ('ups_battery', 'ups') THEN 'floor_cabinet'
    WHEN u_size = 0 THEN 'desktop'
    ELSE 'rack'
END
WHERE form_factor = 'rack' AND u_size = 0;

CREATE INDEX IF NOT EXISTS idx_device_profiles_form_factor ON device_profiles(form_factor);

ALTER TABLE racks
    ADD COLUMN IF NOT EXISTS max_load_kg NUMERIC(7,2) NOT NULL DEFAULT 1000;

ALTER TABLE racks DROP CONSTRAINT IF EXISTS racks_max_load_kg_check;
ALTER TABLE racks ADD CONSTRAINT racks_max_load_kg_check
    CHECK (max_load_kg > 0 AND max_load_kg <= 20000);

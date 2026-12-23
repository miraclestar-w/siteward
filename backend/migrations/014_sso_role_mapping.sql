-- 014: SSO Claim-to-Role mapping and backup restore drill support

ALTER TABLE sso_providers
  ADD COLUMN IF NOT EXISTS role_claim TEXT NOT NULL DEFAULT 'groups',
  ADD COLUMN IF NOT EXISTS role_mapping JSONB NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS sync_role_on_login BOOLEAN NOT NULL DEFAULT false;

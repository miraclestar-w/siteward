-- Immediate server-side JWT session revocation timestamp.
-- Any JWT issued before token_valid_after is immediately rejected on auth check,
-- ensuring logout, password change, role/scope change, and user deactivation take effect at once.
ALTER TABLE users
  ADD COLUMN IF NOT EXISTS token_valid_after TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z';

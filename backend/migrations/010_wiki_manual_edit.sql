-- 010_wiki_manual_edit.sql: Support manual Wiki edits/custom pages while preserving automatic ledger sync opt-out
ALTER TABLE wiki_sync_pages ADD COLUMN IF NOT EXISTS manual_override BOOLEAN NOT NULL DEFAULT false;

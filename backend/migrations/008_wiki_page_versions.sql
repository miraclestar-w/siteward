-- 008_wiki_page_versions.sql: Immutable version history for every Wiki ledger, SOP, archive, QA & report update

ALTER TABLE wiki_sync_pages ADD COLUMN IF NOT EXISTS current_version INT NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS wiki_page_versions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_key        TEXT NOT NULL,
    version        INT NOT NULL,
    section        TEXT NOT NULL,
    title          TEXT NOT NULL,
    content_hash   TEXT NOT NULL,
    markdown       TEXT NOT NULL,
    synced_by      TEXT NOT NULL DEFAULT 'admin',
    change_summary TEXT NOT NULL DEFAULT 'manual',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (doc_key, version)
);
CREATE INDEX IF NOT EXISTS idx_wiki_ver_doc ON wiki_page_versions (doc_key, version DESC);

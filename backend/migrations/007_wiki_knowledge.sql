-- 007_wiki_knowledge.sql: Wiki Archive Sync, Live Ledger Snapshots & Operations QA Library

CREATE SEQUENCE IF NOT EXISTS seq_qa_code START 1001;

CREATE TABLE IF NOT EXISTS knowledge_qa (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code               TEXT UNIQUE NOT NULL,
    category           TEXT NOT NULL DEFAULT 'governance_policy',
    question           TEXT NOT NULL,
    answer_md          TEXT NOT NULL,
    tags               TEXT[] NOT NULL DEFAULT '{}'::text[],
    device_model       TEXT NOT NULL DEFAULT '',
    carrier            TEXT NOT NULL DEFAULT '',
    source_incident_id UUID REFERENCES incidents(id) ON DELETE SET NULL,
    wiki_url           TEXT NOT NULL DEFAULT '',
    created_by         TEXT NOT NULL DEFAULT 'admin',
    updated_by         TEXT NOT NULL DEFAULT 'admin',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_qa_cat ON knowledge_qa (category, updated_at DESC);

CREATE TABLE IF NOT EXISTS wiki_sync_configs (
    id                 TEXT PRIMARY KEY DEFAULT 'default',
    provider           TEXT NOT NULL DEFAULT 'builtin_markdown',
    base_url           TEXT NOT NULL DEFAULT '',
    space_key          TEXT NOT NULL DEFAULT 'siteward-kb',
    api_token          TEXT NOT NULL DEFAULT '',
    auto_sync_on_close BOOLEAN NOT NULL DEFAULT true,
    enabled            BOOLEAN NOT NULL DEFAULT true,
    updated_by         TEXT NOT NULL DEFAULT 'system',
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO wiki_sync_configs (id) VALUES ('default') ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS wiki_sync_pages (
    doc_key        TEXT PRIMARY KEY,
    section        TEXT NOT NULL,
    title          TEXT NOT NULL,
    content_hash   TEXT NOT NULL,
    markdown       TEXT NOT NULL,
    external_url   TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    synced_by      TEXT NOT NULL DEFAULT 'admin'
);
CREATE INDEX IF NOT EXISTS idx_wiki_pages_section ON wiki_sync_pages (section, doc_key);

CREATE TABLE IF NOT EXISTS wiki_sync_runs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider      TEXT NOT NULL,
    trigger_mode  TEXT NOT NULL DEFAULT 'manual',
    pages_total   INT NOT NULL DEFAULT 0,
    pages_updated INT NOT NULL DEFAULT 0,
    pages_skipped INT NOT NULL DEFAULT 0,
    status        TEXT NOT NULL DEFAULT 'success',
    summary       TEXT NOT NULL DEFAULT '',
    triggered_by  TEXT NOT NULL DEFAULT 'admin',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wiki_runs_time ON wiki_sync_runs (created_at DESC);

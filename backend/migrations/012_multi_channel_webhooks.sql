-- SiteWard Multi-Channel Escalation Webhooks (WeCom / Feishu alongside DingTalk)
-- Backward-compatible ALTER TABLE on alert_rules_config

ALTER TABLE alert_rules_config
    ADD COLUMN IF NOT EXISTS wecom_webhook  TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS wecom_enabled  BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS feishu_webhook TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS feishu_enabled BOOLEAN NOT NULL DEFAULT false;

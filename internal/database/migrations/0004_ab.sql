-- A/B variants for campaign send nodes.
ALTER TABLE outbound_messages ADD COLUMN variant TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_outbound_variant ON outbound_messages(campaign_id,variant,status);

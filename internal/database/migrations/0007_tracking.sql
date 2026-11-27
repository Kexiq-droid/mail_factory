-- Capability tokens for optional open/click tracking.
CREATE TABLE tracking_tokens (
    token TEXT PRIMARY KEY,
    message_id INTEGER NOT NULL REFERENCES outbound_messages(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('open','click')),
    target_url TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_tracking_tokens_message ON tracking_tokens(message_id,kind);

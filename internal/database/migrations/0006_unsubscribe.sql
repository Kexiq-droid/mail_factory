-- Capability tokens for public one-click unsubscribe links.
CREATE TABLE unsubscribe_tokens (
    token TEXT PRIMARY KEY,
    email TEXT NOT NULL COLLATE NOCASE,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    used_at TEXT
);
CREATE INDEX idx_unsubscribe_tokens_email ON unsubscribe_tokens(email);

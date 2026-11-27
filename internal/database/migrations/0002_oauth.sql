-- OAuth desktop flow support (Google).
CREATE TABLE oauth_clients (
    provider TEXT PRIMARY KEY CHECK (provider IN ('google')),
    client_id TEXT NOT NULL,
    client_secret_ref TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

ALTER TABLE oauth_states ADD COLUMN payload_json TEXT NOT NULL DEFAULT '{}';

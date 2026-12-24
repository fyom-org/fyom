-- Migration 0032: stable LAN discovery identity.
--
-- A discovery id is a random UUID persisted for the installation. It
-- lets clients recognize the same advertised server across address
-- changes. It is not an authentication credential.

CREATE TABLE IF NOT EXISTS discovery_identity (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    node_id TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
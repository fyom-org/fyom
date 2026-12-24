-- Migration 0032 rollback: remove LAN discovery identity.

DROP TABLE IF EXISTS discovery_identity;
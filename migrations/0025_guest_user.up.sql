-- Migration 0025: generic disabled flag + singleton guest identity.
ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX idx_users_guest_singleton ON users (role) WHERE role = 'guest';

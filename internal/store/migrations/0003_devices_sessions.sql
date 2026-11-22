-- Devices, their sessions, and one-time codes (pairing, rescue login).
-- There is no user table: the owner is the OIDC subject set in the
-- configuration, and heraut stores no password.

CREATE TABLE devices (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  kind         TEXT NOT NULL CHECK (kind IN ('web','android','gotify_client')),
  created_at   INTEGER NOT NULL,
  last_seen_at INTEGER,
  revoked_at   INTEGER
);

CREATE TABLE sessions (
  id           INTEGER PRIMARY KEY,
  device_id    INTEGER NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  token_hash   BLOB NOT NULL UNIQUE,
  kind         TEXT NOT NULL CHECK (kind IN ('cookie','bearer','gotify')),
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER,            -- NULL: long-lived token, revocable
  last_seen_at INTEGER,
  user_agent   TEXT,
  oidc_sub     TEXT                -- subject that opened the session (audit)
);
CREATE INDEX sessions_device ON sessions(device_id);

CREATE TABLE one_time_codes (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('pair_gotify','pair_native','login_link')),
  code_hash   BLOB NOT NULL UNIQUE,
  device_name TEXT,
  created_at  INTEGER NOT NULL,
  expires_at  INTEGER NOT NULL,
  used_at     INTEGER
);

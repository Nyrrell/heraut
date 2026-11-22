-- Channels, their categories, ingest tokens and the audit log.
-- Dates are Unix milliseconds. JSON columns are TEXT validated by the app.

CREATE TABLE categories (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  position   INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);

CREATE TABLE channels (
  id               INTEGER PRIMARY KEY,
  slug             TEXT NOT NULL UNIQUE,
  name             TEXT NOT NULL,
  category_id      INTEGER REFERENCES categories(id) ON DELETE SET NULL,
  icon             TEXT,
  color            INTEGER CHECK (color BETWEEN 0 AND 16777215),
  position         INTEGER NOT NULL DEFAULT 0,
  default_mode     TEXT NOT NULL DEFAULT 'normal' CHECK (default_mode IN ('normal','silent','mute')),
  retention_days   INTEGER CHECK (retention_days > 0),
  retention_count  INTEGER CHECK (retention_count > 0),
  last_read_msg_id INTEGER NOT NULL DEFAULT 0,
  gotify_app_id    INTEGER UNIQUE,
  created_at       INTEGER NOT NULL
);

CREATE TABLE ingest_tokens (
  id                 INTEGER PRIMARY KEY,
  name               TEXT NOT NULL,
  kind               TEXT NOT NULL CHECK (kind IN ('native','gotify','discord')),
  prefix             TEXT NOT NULL UNIQUE,
  secret_hash        BLOB NOT NULL UNIQUE,
  webhook_id         TEXT UNIQUE,
  default_channel_id INTEGER NOT NULL REFERENCES channels(id),
  allowed_channels   TEXT NOT NULL DEFAULT '[]',
  rate_per_min       INTEGER NOT NULL DEFAULT 60 CHECK (rate_per_min > 0),
  created_at         INTEGER NOT NULL,
  last_used_at       INTEGER,
  revoked_at         INTEGER,
  CHECK ((kind = 'discord') = (webhook_id IS NOT NULL))
);
CREATE INDEX ingest_tokens_default_channel ON ingest_tokens(default_channel_id);

CREATE TABLE audit_log (
  id     INTEGER PRIMARY KEY,
  at     INTEGER NOT NULL,
  event  TEXT NOT NULL,
  detail TEXT
);

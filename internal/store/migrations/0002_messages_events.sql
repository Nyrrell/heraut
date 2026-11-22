-- Messages and the event log (base of real time and catch-up).

CREATE TABLE messages (
  id             INTEGER PRIMARY KEY,
  channel_id     INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  token_id       INTEGER REFERENCES ingest_tokens(id) ON DELETE SET NULL,
  priority       TEXT NOT NULL CHECK (priority IN ('silent','normal','urgent')),
  title          TEXT,
  content        TEXT,
  -- 'text' is shown as is (Gotify without contentType text/markdown).
  content_format TEXT NOT NULL DEFAULT 'markdown' CHECK (content_format IN ('markdown','text')),
  embeds         TEXT NOT NULL DEFAULT '[]',
  author_name    TEXT,
  author_icon    TEXT,
  click_url      TEXT,
  extras         TEXT NOT NULL DEFAULT '{}',
  dedupe_key     TEXT,
  created_at     INTEGER NOT NULL
);
CREATE INDEX messages_channel ON messages(channel_id, id);
CREATE UNIQUE INDEX messages_dedupe ON messages(token_id, dedupe_key) WHERE dedupe_key IS NOT NULL;

CREATE TABLE events (
  seq        INTEGER PRIMARY KEY AUTOINCREMENT, -- monotonic, never reused
  type       TEXT NOT NULL,
  payload    TEXT NOT NULL,
  created_at INTEGER NOT NULL
);

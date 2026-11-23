-- The delivery queue: one row per message and push transport to reach
-- (the first enabled push transport of each device). Written in the same
-- transaction as the message; a worker sends them.

CREATE TABLE deliveries (
  id              INTEGER PRIMARY KEY,
  message_id      INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  transport_id    INTEGER NOT NULL REFERENCES device_transports(id) ON DELETE CASCADE,
  level           TEXT NOT NULL CHECK (level IN ('silent','normal','urgent')),
  status          TEXT NOT NULL CHECK (status IN ('pending','sent','failed','skipped')),
  attempts        INTEGER NOT NULL DEFAULT 0,
  next_attempt_at INTEGER NOT NULL,
  created_at      INTEGER NOT NULL,
  last_error      TEXT              -- never a full endpoint URL nor a key
);
CREATE INDEX deliveries_pending ON deliveries(status, next_attempt_at);
CREATE INDEX deliveries_message ON deliveries(message_id);
CREATE INDEX deliveries_transport ON deliveries(transport_id);

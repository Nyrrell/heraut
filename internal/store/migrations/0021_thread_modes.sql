-- The notification mode of a thread, for every device: it can only quiet
-- the channel's mode (the quieter of both applies). No row: the channel's.
CREATE TABLE thread_modes (
  channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  thread_key TEXT NOT NULL CHECK (thread_key <> ''),
  mode       TEXT NOT NULL CHECK (mode IN ('silent','mute')),
  PRIMARY KEY (channel_id, thread_key)
);

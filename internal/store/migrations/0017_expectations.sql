-- The rhythm expected of a channel (thread_key '') or of a thread of it,
-- for the home page's quiet channels. No row: learned from the history.
-- every: an interval (90m, 1d, 1mo), 'none' (never watched) or '' (learned,
-- with a grace of its own); grace: the margin before it counts as quiet
-- ('': half the interval, at most a day). applied: what the file applied
-- with "heraut admin apply" last gave (JSON {every, grace}), NULL if it
-- gave nothing: as for channels (0014), a value follows the file only if
-- the file changed it since, so "Ignorer" in the app holds.
CREATE TABLE expectations (
  channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  thread_key TEXT NOT NULL DEFAULT '',
  every      TEXT NOT NULL DEFAULT '',
  grace      TEXT NOT NULL DEFAULT '',
  applied    TEXT,
  PRIMARY KEY (channel_id, thread_key)
);

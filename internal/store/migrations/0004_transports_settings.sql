-- How each device is reached (its transports), and its notification
-- settings per channel. The delivery queue (deliveries) comes with the
-- first push transport (Web Push).

CREATE TABLE device_transports (
  id              INTEGER PRIMARY KEY,
  device_id       INTEGER NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  kind            TEXT NOT NULL,             -- 'gotify_ws' | 'webpush' | 'unifiedpush' | ...
  rank            INTEGER NOT NULL DEFAULT 0, -- preference order (0 = main)
  config          TEXT NOT NULL DEFAULT '{}', -- JSON, depends on the kind
  enabled         INTEGER NOT NULL DEFAULT 1,
  created_at      INTEGER NOT NULL,
  last_ok_at      INTEGER,
  failures        INTEGER NOT NULL DEFAULT 0,
  disabled_reason TEXT                        -- 'gone', 'too_many_failures', 'user'
);
CREATE INDEX device_transports_device ON device_transports(device_id);

-- A missing row means "use the channel's default_mode".
CREATE TABLE device_channel_settings (
  device_id  INTEGER NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  mode       TEXT NOT NULL CHECK (mode IN ('normal','silent','mute')),
  PRIMARY KEY (device_id, channel_id)
);

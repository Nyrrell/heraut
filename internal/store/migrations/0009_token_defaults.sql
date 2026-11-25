-- Defaults of a token, applied when a message does not set them: a third
-- party tool (Discord webhook format) gets its identity and level without
-- parameters in its URL. NULL: none.
ALTER TABLE ingest_tokens ADD COLUMN default_sender TEXT;
ALTER TABLE ingest_tokens ADD COLUMN default_avatar TEXT;
ALTER TABLE ingest_tokens ADD COLUMN default_priority TEXT CHECK (default_priority IN ('silent', 'normal', 'urgent'));
ALTER TABLE ingest_tokens ADD COLUMN default_tone TEXT CHECK (default_tone IN ('success', 'info', 'warning', 'error'));

-- Linked messages: a message with the thread key of earlier ones in its
-- channel (an alert, then its "resolved") supersedes them. They stay, shown
-- folded under it, and their notifications are replaced.
ALTER TABLE messages ADD COLUMN thread_key TEXT;
-- The message that superseded this one (NULL: the latest of its thread).
ALTER TABLE messages ADD COLUMN superseded_by INTEGER REFERENCES messages(id) ON DELETE SET NULL;
-- The ids this message superseded when it arrived (JSON list).
ALTER TABLE messages ADD COLUMN replaces TEXT NOT NULL DEFAULT '[]';
CREATE INDEX messages_thread ON messages(channel_id, thread_key) WHERE thread_key IS NOT NULL;

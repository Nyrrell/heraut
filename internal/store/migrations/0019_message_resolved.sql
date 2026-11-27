-- A problem marked as resolved by hand (ms): for alerts that never send
-- their own resolution. NULL: not marked.
ALTER TABLE messages ADD COLUMN resolved_at INTEGER;

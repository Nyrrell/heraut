-- A resolution (tone success) in a thread records how long the trouble
-- lasted: from the first alert of its last run to the resolution.
ALTER TABLE messages ADD COLUMN outage_ms INTEGER;

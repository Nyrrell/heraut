-- The buttons of a message (JSON array of store.Action): what each one
-- calls (kept here, never sent to the clients) and its last result.
ALTER TABLE messages ADD COLUMN actions TEXT NOT NULL DEFAULT '[]';

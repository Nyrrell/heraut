-- Tone of a message: tints it in the client (left border and background),
-- like urgent messages. NULL: none (urgent messages stay red).
ALTER TABLE messages ADD COLUMN tone TEXT CHECK (tone IN ('success', 'info', 'warning', 'error'));

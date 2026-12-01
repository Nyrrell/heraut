-- A message put aside to deal with later ("À traiter"), then (ms). NULL:
-- not marked. Cleared by hand, or when its trouble ends (store/todo.go).
ALTER TABLE messages ADD COLUMN todo_at INTEGER;
CREATE INDEX messages_todo ON messages (todo_at) WHERE todo_at IS NOT NULL;

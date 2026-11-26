-- Full-text search of messages: title, text, sender and the text of the
-- embeds (titles, descriptions, fields, author, footer). The rowid is the
-- message id; triggers keep the index in step with the messages, deletions
-- by retention or with a channel included. Accents are ignored.
CREATE VIRTUAL TABLE messages_fts USING fts5(
  title, content, sender, embeds,
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER messages_fts_insert AFTER INSERT ON messages BEGIN
  INSERT INTO messages_fts (rowid, title, content, sender, embeds) VALUES (
    NEW.id, COALESCE(NEW.title, ''), COALESCE(NEW.content, ''), COALESCE(NEW.author_name, ''),
    COALESCE((SELECT group_concat(value, ' ') FROM json_tree(NEW.embeds)
              WHERE type = 'text' AND key IN ('title', 'description', 'name', 'value', 'text')), ''));
END;

CREATE TRIGGER messages_fts_delete AFTER DELETE ON messages BEGIN
  DELETE FROM messages_fts WHERE rowid = OLD.id;
END;

CREATE TRIGGER messages_fts_update AFTER UPDATE OF title, content, author_name, embeds ON messages BEGIN
  DELETE FROM messages_fts WHERE rowid = OLD.id;
  INSERT INTO messages_fts (rowid, title, content, sender, embeds) VALUES (
    NEW.id, COALESCE(NEW.title, ''), COALESCE(NEW.content, ''), COALESCE(NEW.author_name, ''),
    COALESCE((SELECT group_concat(value, ' ') FROM json_tree(NEW.embeds)
              WHERE type = 'text' AND key IN ('title', 'description', 'name', 'value', 'text')), ''));
END;

INSERT INTO messages_fts (rowid, title, content, sender, embeds)
SELECT id, COALESCE(title, ''), COALESCE(content, ''), COALESCE(author_name, ''),
       COALESCE((SELECT group_concat(value, ' ') FROM json_tree(messages.embeds)
                 WHERE type = 'text' AND key IN ('title', 'description', 'name', 'value', 'text')), '')
FROM messages;

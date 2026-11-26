-- The values a file applied with "heraut admin apply" last gave a managed
-- channel (JSON). A later apply changes a field only if the file changed
-- it since: what was changed in the app stays. NULL: not applied yet.
ALTER TABLE channels ADD COLUMN applied TEXT;

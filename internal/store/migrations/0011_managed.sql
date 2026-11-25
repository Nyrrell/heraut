-- Items declared in a file applied with "heraut admin apply": read-only in
-- the web client and the API, the file is their source of truth.
ALTER TABLE categories ADD COLUMN managed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE channels ADD COLUMN managed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ingest_tokens ADD COLUMN managed INTEGER NOT NULL DEFAULT 0;

-- Images downloaded at ingestion (step 8). The file is
-- <data>/blobs/<sha256>; messages point to /api/v1/blobs/<sha256>.

CREATE TABLE blobs (
  sha256     TEXT PRIMARY KEY,  -- hex, of the content
  mime       TEXT NOT NULL,     -- checked against the content
  size       INTEGER NOT NULL,
  created_at INTEGER NOT NULL
);

-- Which messages use which blobs. A blob without any row here is an
-- orphan: the hourly job deletes it (after a grace delay, so that a blob
-- fetched for a message being stored is not removed in between).
CREATE TABLE message_blobs (
  message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  sha256     TEXT NOT NULL REFERENCES blobs(sha256),
  PRIMARY KEY (message_id, sha256)
);
CREATE INDEX message_blobs_sha256 ON message_blobs(sha256);

-- The owner's login password (optional, besides OIDC): its argon2id hash
-- in the PHC format (internal/password). One row at most.
CREATE TABLE login_password (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  hash       TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

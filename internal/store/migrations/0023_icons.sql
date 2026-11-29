-- Icons of channels, categories and avatars named after a public icon set
-- (mdi-server, si-proxmox, sh-sonarr, sonarr): the server downloads them
-- once and keeps them, so that clients never contact the CDN.
-- kind 'path': the SVG path of a 24x24 monochrome icon (data is its "d");
-- kind 'image': a PNG logo (data is the file).
CREATE TABLE icons (
  ref        TEXT PRIMARY KEY,
  kind       TEXT NOT NULL CHECK (kind IN ('path', 'image')),
  data       BLOB NOT NULL,
  fetched_at INTEGER NOT NULL
);

-- Categories get an icon, like channels. NULL: none.
ALTER TABLE categories ADD COLUMN icon TEXT;
-- What a file applied with "heraut admin apply" last gave a managed
-- category (JSON: its icon, and its position when written). Like a
-- channel's (0014), a field follows the file only if the file changed it
-- since: a category moved or given an icon in the app keeps it. NULL: not
-- applied yet.
ALTER TABLE categories ADD COLUMN applied TEXT;

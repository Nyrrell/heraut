-- The position a file applied with "heraut admin apply" last gave a
-- managed category, when it writes one. Like a channel's (0014), the
-- position follows the file only if the file changed it since: a category
-- moved in the app stays where it was put. NULL: none written.
ALTER TABLE categories ADD COLUMN applied_position INTEGER;

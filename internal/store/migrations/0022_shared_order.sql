-- Categories and channels without a category now share one order in the
-- sidebar: their positions count in the same sequence (a channel without
-- a category can sit between two categories). Renumber them so that the
-- sidebar looks as before: the channels without a category first, then
-- the categories. Ties were broken by id in the clients. The ranks are
-- taken before any row changes (an UPDATE would see its own changes).
CREATE TEMP TABLE shared_order AS
  SELECT 'channel' AS kind, id, ROW_NUMBER() OVER (ORDER BY position, id) - 1 AS rank
  FROM channels WHERE category_id IS NULL
  UNION ALL
  SELECT 'category', id,
         (SELECT COUNT(*) FROM channels WHERE category_id IS NULL) + ROW_NUMBER() OVER (ORDER BY position, id) - 1
  FROM categories;

UPDATE channels SET position = (SELECT rank FROM shared_order WHERE kind = 'channel' AND shared_order.id = channels.id)
WHERE category_id IS NULL;
UPDATE categories SET position = (SELECT rank FROM shared_order WHERE kind = 'category' AND shared_order.id = categories.id);

DROP TABLE shared_order;

-- When the interval was last declared or changed (ms): a declared series
-- that has sent nothing yet is late from there. Existing ones: from now.
ALTER TABLE expectations ADD COLUMN declared_at INTEGER;
UPDATE expectations SET declared_at = CAST(strftime('%s', 'now') AS INTEGER) * 1000;

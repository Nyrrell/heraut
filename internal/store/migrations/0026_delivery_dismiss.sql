-- A delivery either shows a message ('notify') or closes the notification
-- of a message read or dealt with elsewhere ('dismiss'): browsers have no
-- live stream, so they get a push for it (store/deliveries.go).
ALTER TABLE deliveries ADD COLUMN kind TEXT NOT NULL DEFAULT 'notify' CHECK (kind IN ('notify', 'dismiss'));

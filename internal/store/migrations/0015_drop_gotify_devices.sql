-- The Gotify compatibility was removed (v0.6.0): the Gotify apps paired as
-- devices go, with their sessions and settings, and so do unused pairing
-- codes for them. Gotify tokens stay, to be regenerated as heraut tokens;
-- the columns of the import (gotify_app_id, extras) stay, unused.
DELETE FROM devices WHERE kind = 'gotify_client';
DELETE FROM one_time_codes WHERE kind = 'pair_gotify';

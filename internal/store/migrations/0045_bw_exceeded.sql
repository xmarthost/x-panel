-- Accounts whose monthly traffic is used up: their sites answer 509.
-- bw_lifted is the month (YYYY-MM) for which an administrator lifted that.
ALTER TABLE users ADD COLUMN bw_exceeded INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN bw_lifted TEXT NOT NULL DEFAULT '';
-- 0 = the retention of the server applies.
ALTER TABLE log_prefs ADD COLUMN retention_set INTEGER NOT NULL DEFAULT 1;

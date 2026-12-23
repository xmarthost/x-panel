-- Packages also carry the settings a new account starts with; accounts can
-- have their own mailing list limit; the spam filter gets a spam folder and
-- an automatic delete score.
ALTER TABLE packages ADD COLUMN max_lists INTEGER NOT NULL DEFAULT -1;
ALTER TABLE packages ADD COLUMN shell TEXT NOT NULL DEFAULT 'none' CHECK (shell IN ('none','jailed','normal'));
ALTER TABLE packages ADD COLUMN dedicated_ip INTEGER NOT NULL DEFAULT 0 CHECK (dedicated_ip IN (0,1));
ALTER TABLE packages ADD COLUMN lang TEXT NOT NULL DEFAULT '';
ALTER TABLE account_overrides ADD COLUMN max_lists INTEGER;
ALTER TABLE mail_spam ADD COLUMN box INTEGER NOT NULL DEFAULT 1;
ALTER TABLE mail_spam ADD COLUMN delete_score INTEGER NOT NULL DEFAULT 0;

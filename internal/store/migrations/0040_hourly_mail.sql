-- Messages a domain may send in one hour; -1 = the server's setting applies.
-- Account: NULL = as the package says.
ALTER TABLE packages ADD COLUMN hourly_mail INTEGER NOT NULL DEFAULT -1;
ALTER TABLE account_overrides ADD COLUMN hourly_mail INTEGER;

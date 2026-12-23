-- Account functions of the administrator panel (additive only).
-- demo: the account can look at everything in its panel and change nothing.
ALTER TABLE users ADD COLUMN demo INTEGER NOT NULL DEFAULT 0;
-- must_change_password: the next login has to set a new password first.
ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0;

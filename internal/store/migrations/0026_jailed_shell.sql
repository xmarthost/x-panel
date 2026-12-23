-- Shell access has three states: none, jailed (own files only) and normal.
-- shell_jailed only counts while shell_access is 1.
ALTER TABLE account_overrides ADD COLUMN shell_jailed INTEGER NOT NULL DEFAULT 0 CHECK (shell_jailed IN (0,1));

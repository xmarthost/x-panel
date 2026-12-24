-- Web Disk: extra logins of an account for its folders (WebDAV on port 2078).
CREATE TABLE webdisk_accounts (
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  login      TEXT NOT NULL UNIQUE,          -- name@domain
  dir        TEXT NOT NULL DEFAULT '',      -- below the home, '' = the home
  readonly   INTEGER NOT NULL DEFAULT 0,
  enabled    INTEGER NOT NULL DEFAULT 1,
  hash       TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX webdisk_accounts_user ON webdisk_accounts(user_id);

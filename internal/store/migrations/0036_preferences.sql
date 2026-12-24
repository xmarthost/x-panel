-- Contact details and notices of an account. "off" lists the notices the
-- account does not want (JSON array); a new notice is on until turned off.
CREATE TABLE user_contact (
  user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  email2     TEXT NOT NULL DEFAULT '',
  off        TEXT NOT NULL DEFAULT '["login","login_all"]',
  push       INTEGER NOT NULL DEFAULT 0,
  toast      TEXT NOT NULL DEFAULT ''
);
-- Notices that were sent and must not be sent again while their cause lasts.
CREATE TABLE user_notices (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind    TEXT NOT NULL,
  ref     TEXT NOT NULL DEFAULT '',
  at      INTEGER NOT NULL,
  PRIMARY KEY(user_id, kind, ref)
);
-- Networks an account logged in from before.
CREATE TABLE login_networks (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  net     TEXT NOT NULL,
  at      INTEGER NOT NULL,
  PRIMARY KEY(user_id, net)
);
-- User Manager: one person with one login for mail, FTP and Web Disk.
CREATE TABLE sub_users (
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  login      TEXT NOT NULL UNIQUE,
  full_name  TEXT NOT NULL DEFAULT '',
  contact    TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE INDEX sub_users_user ON sub_users(user_id);
ALTER TABLE password_links ADD COLUMN sub_id INTEGER REFERENCES sub_users(id) ON DELETE CASCADE;
-- Last virus scan of an account.
CREATE TABLE virus_scans (
  user_id  INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  scope    TEXT NOT NULL,
  status   TEXT NOT NULL,
  started  INTEGER NOT NULL,
  finished INTEGER NOT NULL DEFAULT 0,
  total    INTEGER NOT NULL DEFAULT 0,
  files    INTEGER NOT NULL DEFAULT 0,
  bytes    INTEGER NOT NULL DEFAULT 0,
  skipped  INTEGER NOT NULL DEFAULT 0,
  current  TEXT NOT NULL DEFAULT '',
  found    TEXT NOT NULL DEFAULT '[]',
  error    TEXT NOT NULL DEFAULT ''
);

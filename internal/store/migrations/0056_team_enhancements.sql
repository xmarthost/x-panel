-- Manage Team: people who sign in to one account with a password of their own
-- and only part of its functions.
CREATE TABLE team_users (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  login         TEXT NOT NULL UNIQUE,           -- name@main domain
  password_hash TEXT NOT NULL,
  full_name     TEXT NOT NULL DEFAULT '',
  contact       TEXT NOT NULL DEFAULT '',
  notes         TEXT NOT NULL DEFAULT '',
  roles         TEXT NOT NULL DEFAULT '',        -- admin database email web
  suspended     INTEGER NOT NULL DEFAULT 0,
  expires_at    INTEGER NOT NULL DEFAULT 0,      -- 0 = never
  last_login    INTEGER NOT NULL DEFAULT 0,
  created_at    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX team_users_user ON team_users(user_id);
ALTER TABLE sessions ADD COLUMN team_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN max_team INTEGER NOT NULL DEFAULT 7;
ALTER TABLE account_overrides ADD COLUMN max_team INTEGER;

-- Manage Account Enhancements: functions an account gets on top of its package.
CREATE TABLE enhancements (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  features   TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE account_enhancements (
  enh_id  INTEGER NOT NULL REFERENCES enhancements(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (enh_id, user_id)
) WITHOUT ROWID;

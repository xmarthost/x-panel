-- Accounts without scheduled backups, further destinations, and the restoration queue.
CREATE TABLE backup_off (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE backup_targets (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  kind        TEXT NOT NULL,             -- s3 | sftp | local
  conf        TEXT NOT NULL DEFAULT '{}', -- without the keys: they are in the secret store
  enabled     INTEGER NOT NULL DEFAULT 1,
  checked_at  INTEGER NOT NULL DEFAULT 0,
  check_error TEXT NOT NULL DEFAULT '',
  copied_at   INTEGER NOT NULL DEFAULT 0,
  copy_error  TEXT NOT NULL DEFAULT ''
);
CREATE TABLE restore_queue (
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  target_id   INTEGER NOT NULL DEFAULT 0, -- 0 = this server
  snapshot    TEXT NOT NULL,
  dumps       TEXT NOT NULL DEFAULT '[]', -- [{"db":"…","snapshot":"…"}]
  taken_at    INTEGER NOT NULL,
  home        INTEGER NOT NULL DEFAULT 1,
  mail        INTEGER NOT NULL DEFAULT 1,
  status      TEXT NOT NULL DEFAULT 'pending', -- pending | running | done | failed
  error       TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL,
  finished_at INTEGER NOT NULL DEFAULT 0
);

-- List Accounts (additive only): suspension time and lock, custom limits per
-- account, cached disk usage, accounts being moved or renamed.
ALTER TABLE users ADD COLUMN suspended_at INTEGER NOT NULL DEFAULT 0;
-- 1 = only an administrator may unsuspend (a reseller cannot)
ALTER TABLE users ADD COLUMN suspend_locked INTEGER NOT NULL DEFAULT 0;

-- NULL = the package value, -1 = unlimited (see 0013_adminx.sql)
ALTER TABLE account_overrides ADD COLUMN disk_mb INTEGER;
ALTER TABLE account_overrides ADD COLUMN bandwidth_mb INTEGER;
ALTER TABLE account_overrides ADD COLUMN max_aliases INTEGER;
ALTER TABLE account_overrides ADD COLUMN max_email INTEGER;
ALTER TABLE account_overrides ADD COLUMN max_db INTEGER;
ALTER TABLE account_overrides ADD COLUMN max_ftp INTEGER;
ALTER TABLE account_overrides ADD COLUMN mail_quota_mb INTEGER;

CREATE TABLE IF NOT EXISTS account_usage (
  user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  disk_bytes INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

-- A row exists while an account is being moved or renamed; every other action
-- on the account is refused meanwhile. The job deletes it.
CREATE TABLE IF NOT EXISTS account_relocations (
  user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  job_id     TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0
);

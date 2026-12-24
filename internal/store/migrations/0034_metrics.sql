-- Hourly traffic, statistics programs and log archives.
CREATE TABLE IF NOT EXISTS bw_hourly (
  domain  TEXT NOT NULL,             -- FTP: the account's main domain
  service TEXT NOT NULL DEFAULT 'http', -- http | ftp
  hour    INTEGER NOT NULL,          -- unix time of the full hour
  bytes   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (domain, service, hour)
);
CREATE INDEX IF NOT EXISTS bw_hourly_hour ON bw_hourly(hour);
-- Where the statistics of a log stopped. source: web:<domain> or ftp:<user id>.
CREATE TABLE IF NOT EXISTS stats_state (
  source     TEXT PRIMARY KEY,
  inode      INTEGER NOT NULL DEFAULT 0,
  offset     INTEGER NOT NULL DEFAULT 0,
  failed     TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS log_prefs (
  user_id        INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  archive        INTEGER NOT NULL DEFAULT 1,
  drop_previous  INTEGER NOT NULL DEFAULT 1,
  retention_days INTEGER NOT NULL DEFAULT 0 -- 0 = keep
);
-- Programs switched off for a domain.
CREATE TABLE IF NOT EXISTS stats_off (
  domain  TEXT NOT NULL,
  program TEXT NOT NULL,
  PRIMARY KEY (domain, program)
);

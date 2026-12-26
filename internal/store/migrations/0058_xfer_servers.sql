-- Servers linked with the Transfer Tool. The password or key is in the secret store.
CREATE TABLE xfer_servers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  host TEXT NOT NULL,
  port INTEGER NOT NULL DEFAULT 22,
  user TEXT NOT NULL DEFAULT 'root',
  auth TEXT NOT NULL DEFAULT 'password',
  allow_private INTEGER NOT NULL DEFAULT 0,
  secret_name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  UNIQUE(host, port, user)
);

-- Accounts are sent to other servers too.
CREATE TABLE xfer_runs_new (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('fetch','import','export','copy','convert','push')),
  archive     TEXT NOT NULL,
  format      TEXT NOT NULL DEFAULT '',
  username    TEXT NOT NULL DEFAULT '',
  job_id      TEXT NOT NULL UNIQUE,
  actor_id    INTEGER NOT NULL DEFAULT 0,
  status      TEXT NOT NULL DEFAULT 'queued',
  report      TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL,
  finished_at INTEGER NOT NULL DEFAULT 0
);
INSERT INTO xfer_runs_new SELECT id, kind, archive, format, username, job_id, actor_id, status, report, created_at, finished_at FROM xfer_runs;
DROP TABLE xfer_runs;
ALTER TABLE xfer_runs_new RENAME TO xfer_runs;
CREATE INDEX xfer_runs_created ON xfer_runs(created_at);

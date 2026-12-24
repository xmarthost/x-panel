-- SPDX-License-Identifier: Apache-2.0
-- Accounts copied straight from another server and addon domains that become
-- accounts are runs of their own kind.
CREATE TABLE xfer_runs_new (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('fetch','import','export','copy','convert')),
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

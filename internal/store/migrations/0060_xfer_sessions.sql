-- SPDX-License-Identifier: Apache-2.0
-- Transfer Tool: one session for each visit to another server, with its queue
-- and the log of every item. The credential is in the secret store.
CREATE TABLE xfer_sessions (
  id TEXT PRIMARY KEY,
  host TEXT NOT NULL,
  remote TEXT NOT NULL DEFAULT '{}',   -- how to reach it, without secrets
  secret_name TEXT NOT NULL DEFAULT '',
  options TEXT NOT NULL DEFAULT '{}',
  info TEXT NOT NULL DEFAULT '{}',     -- what the scan found
  state TEXT NOT NULL DEFAULT 'pending', -- pending | running | paused | aborting | completed | aborted | expired
  actor_id INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  started_at INTEGER NOT NULL DEFAULT 0,
  finished_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE xfer_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT NOT NULL REFERENCES xfer_sessions(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,                  -- package | config | account
  name TEXT NOT NULL,
  payload TEXT NOT NULL DEFAULT '{}',
  archive TEXT NOT NULL DEFAULT '',
  bytes INTEGER NOT NULL DEFAULT 0,
  transfer TEXT NOT NULL DEFAULT 'pending', -- pending | running | ok | failed | aborted | none
  transfer_pct INTEGER NOT NULL DEFAULT 0,
  restore TEXT NOT NULL DEFAULT 'pending',  -- pending | running | ok | warnings | failed | aborted
  restore_pct INTEGER NOT NULL DEFAULT 0,
  UNIQUE(session_id, kind, name)
);
CREATE TABLE xfer_lines (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL REFERENCES xfer_items(id) ON DELETE CASCADE,
  phase TEXT NOT NULL,                 -- transfer | restore
  level TEXT NOT NULL DEFAULT '',      -- '' | head | remote | ok | warn | error
  indent INTEGER NOT NULL DEFAULT 0,
  text TEXT NOT NULL,
  at INTEGER NOT NULL
);
CREATE INDEX xfer_lines_item ON xfer_lines(item_id, phase, id);
ALTER TABLE xfer_runs ADD COLUMN item_id INTEGER NOT NULL DEFAULT 0;

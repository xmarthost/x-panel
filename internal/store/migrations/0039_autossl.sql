-- AutoSSL: accounts that differ from the server's default, and the log of every run.
CREATE TABLE IF NOT EXISTS autossl_users (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  enabled INTEGER NOT NULL CHECK (enabled IN (0,1))
);

CREATE TABLE IF NOT EXISTS autossl_runs (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  account  TEXT NOT NULL DEFAULT '',   -- '' = every account
  started  INTEGER NOT NULL,
  finished INTEGER NOT NULL DEFAULT 0,
  issued   INTEGER NOT NULL DEFAULT 0,
  problems INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS autossl_runs_started ON autossl_runs(started);

CREATE TABLE IF NOT EXISTS autossl_lines (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  run_id  INTEGER NOT NULL REFERENCES autossl_runs(id) ON DELETE CASCADE,
  at      INTEGER NOT NULL,
  level   TEXT NOT NULL,               -- info | ok | warn | error
  account TEXT NOT NULL DEFAULT '',
  text    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS autossl_lines_run ON autossl_lines(run_id);

-- Certificates and signing requests made for the server itself. The private
-- keys are in the secret store.
CREATE TABLE IF NOT EXISTS server_ssl (
  kind    TEXT NOT NULL CHECK (kind IN ('keys','certs','csrs')),
  id      TEXT NOT NULL,
  key_id  TEXT NOT NULL,
  text    TEXT NOT NULL DEFAULT '',
  note    TEXT NOT NULL DEFAULT '',
  created INTEGER NOT NULL,
  PRIMARY KEY (kind, id)
);

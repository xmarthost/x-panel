-- Servers that get copies of the settings of this one. The API token of a
-- server lives in the SecretStore under confcluster.<id>.
CREATE TABLE config_cluster (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  server     TEXT NOT NULL UNIQUE,
  user       TEXT NOT NULL,
  last_copy  INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0
);

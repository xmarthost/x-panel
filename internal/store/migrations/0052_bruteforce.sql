-- Brute-force protection of all services: where a login failed, refused
-- addresses, countries, and what is blocked at the moment.
ALTER TABLE login_failures ADD COLUMN service TEXT NOT NULL DEFAULT '';
ALTER TABLE login_failures ADD COLUMN auth TEXT NOT NULL DEFAULT '';
ALTER TABLE login_failures ADD COLUMN cleared INTEGER NOT NULL DEFAULT 0; -- a right password came after it
CREATE TABLE bf_denylist (
  id         INTEGER PRIMARY KEY,
  ip         TEXT NOT NULL UNIQUE,
  note       TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE bf_countries (
  code   TEXT PRIMARY KEY,
  status TEXT NOT NULL CHECK (status IN ('allow','deny'))
);
CREATE TABLE bf_blocks (
  id      INTEGER PRIMARY KEY,
  kind    TEXT NOT NULL CHECK (kind IN ('ip','day','user')),
  value   TEXT NOT NULL,
  service TEXT NOT NULL DEFAULT '',
  started INTEGER NOT NULL,
  until   INTEGER NOT NULL,
  UNIQUE (kind, value)
);

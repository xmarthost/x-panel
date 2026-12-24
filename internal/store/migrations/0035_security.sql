-- Certificates of the account itself: ssl_own = brought by the account, so it
-- is not replaced before it ends; ssl_names = names chosen for the free
-- certificate ('' = all names of the site).
ALTER TABLE domains ADD COLUMN ssl_own INTEGER NOT NULL DEFAULT 0;
ALTER TABLE domains ADD COLUMN ssl_names TEXT NOT NULL DEFAULT '';
-- Descriptions of the files in ~/ssl.
CREATE TABLE ssl_notes (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind    TEXT NOT NULL,           -- keys, certs or csrs
  item    TEXT NOT NULL,
  note    TEXT NOT NULL,
  PRIMARY KEY (user_id, kind, item)
);
CREATE TABLE ssl_prefs (
  user_id  INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  key_type TEXT NOT NULL DEFAULT ''
);
-- Web settings that count for every site of the account: IP blocker, hotlink
-- protection, MIME types, handlers and compression.
CREATE TABLE webx_accounts (
  user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  config     TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
-- Dynamic DNS names no longer need a website of their own.
CREATE TABLE ddns_names (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  zone_id     INTEGER NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
  name        TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  token_hash  TEXT NOT NULL UNIQUE,
  last_ipv4   TEXT NOT NULL DEFAULT '',
  last_ipv6   TEXT NOT NULL DEFAULT '',
  last_update INTEGER NOT NULL DEFAULT 0,
  created_at  INTEGER NOT NULL
);
CREATE INDEX ddns_names_user ON ddns_names(user_id);
INSERT INTO ddns_names(id,user_id,zone_id,name,token_hash,last_ipv4,last_ipv6,last_update,created_at)
  SELECT h.id, h.user_id, d.parent_id, d.name, h.token_hash, h.last_ipv4, h.last_ipv6, h.last_update, h.created_at
  FROM ddns_hosts h JOIN domains d ON d.id=h.domain_id WHERE d.parent_id IS NOT NULL;
DROP TABLE ddns_hosts;

-- Redirects page: rules per domain (NULL = every domain of the account).
CREATE TABLE web_redirects (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  domain_id INTEGER REFERENCES domains(id) ON DELETE CASCADE,
  path TEXT NOT NULL DEFAULT '',          -- without the leading slash; '' = the start page
  target TEXT NOT NULL,
  code INTEGER NOT NULL DEFAULT 301,      -- 301 | 302
  www TEXT NOT NULL DEFAULT 'both',       -- both | only | no
  wildcard INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX web_redirects_user ON web_redirects(user_id);

-- 0: the site stays reachable over http although it has a certificate.
ALTER TABLE domains ADD COLUMN force_https INTEGER NOT NULL DEFAULT 1;

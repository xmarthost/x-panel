-- Logins through an external provider (OpenID Connect): which identity belongs to which user.
CREATE TABLE ext_links (
  provider   TEXT NOT NULL,
  subject    TEXT NOT NULL,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  used_at    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (provider, subject)
);
CREATE INDEX ext_links_user ON ext_links(user_id);

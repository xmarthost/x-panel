-- What a mailbox may do, folders for plus addressing, and links to set a password.
ALTER TABLE mailboxes ADD COLUMN stop_in INTEGER NOT NULL DEFAULT 0 CHECK (stop_in IN (0,1));
ALTER TABLE mailboxes ADD COLUMN stop_login INTEGER NOT NULL DEFAULT 0 CHECK (stop_login IN (0,1));
ALTER TABLE mailboxes ADD COLUMN out_mode TEXT NOT NULL DEFAULT 'allow' CHECK (out_mode IN ('allow','suspend','hold'));
ALTER TABLE mailboxes ADD COLUMN plus_folders INTEGER NOT NULL DEFAULT 0 CHECK (plus_folders IN (0,1));
CREATE TABLE password_links (
  hash       TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mailbox_id INTEGER REFERENCES mailboxes(id) ON DELETE CASCADE, -- NULL = the panel password
  expires_at INTEGER NOT NULL
);
CREATE INDEX password_links_expires ON password_links(expires_at);

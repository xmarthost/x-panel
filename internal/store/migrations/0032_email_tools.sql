-- Domains whose mail is not greylisted, one per line.
ALTER TABLE mail_spam ADD COLUMN grey_off TEXT NOT NULL DEFAULT '';

-- BoxTrapper: silent list, copies of accepted mail, confirmation messages.
ALTER TABLE mail_boxtrapper ADD COLUMN ignorelist TEXT NOT NULL DEFAULT '[]';
ALTER TABLE mail_boxtrapper ADD COLUMN forwards TEXT NOT NULL DEFAULT '[]';
ALTER TABLE mail_boxtrapper ADD COLUMN keep_days INTEGER NOT NULL DEFAULT 15;
ALTER TABLE mail_boxtrapper ADD COLUMN confirm INTEGER NOT NULL DEFAULT 0;
ALTER TABLE mail_boxtrapper ADD COLUMN subject TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_boxtrapper ADD COLUMN body TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_boxtrapper ADD COLUMN black_body TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_boxtrapper ADD COLUMN token TEXT NOT NULL DEFAULT '';

-- Calendars and contacts: every mailbox signs in with its own password. The
-- panel checks it and passes the request on with the secret stored here.
DROP TABLE IF EXISTS dav_logins;
CREATE TABLE dav_accounts (
  name TEXT PRIMARY KEY,                  -- mailbox address or account name
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  secret TEXT NOT NULL,
  hash TEXT NOT NULL
);
CREATE INDEX dav_accounts_user ON dav_accounts(user_id);
CREATE TABLE dav_shares (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  owner TEXT NOT NULL,
  collection TEXT NOT NULL,
  shared_with TEXT NOT NULL,
  can_write INTEGER NOT NULL DEFAULT 0,
  UNIQUE(owner, collection, shared_with)
);

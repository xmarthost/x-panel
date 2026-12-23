-- The webmail service signs a mailbox in, not an account: such a session
-- belongs to the account and is limited to one address ('' = whole account).
ALTER TABLE sessions ADD COLUMN mailbox TEXT NOT NULL DEFAULT '';
ALTER TABLE once_tokens ADD COLUMN mailbox TEXT NOT NULL DEFAULT '';
-- what the user of a mailbox chooses in the webmail
ALTER TABLE mailboxes ADD COLUMN open_inbox INTEGER NOT NULL DEFAULT 0;
ALTER TABLE mailboxes ADD COLUMN contact TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_sessions_mailbox ON sessions(mailbox) WHERE mailbox<>'';

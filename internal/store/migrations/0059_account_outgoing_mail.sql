-- Outgoing mail of a whole account, programs of its websites included.
ALTER TABLE users ADD COLUMN mail_out TEXT NOT NULL DEFAULT 'allow' CHECK (mail_out IN ('allow','suspend','hold'));

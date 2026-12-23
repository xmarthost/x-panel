-- Email filters with several rules and actions; mailbox_id NULL = a global
-- filter for every mailbox of the account.
CREATE TABLE mail_filter_sets (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  mailbox_id  INTEGER REFERENCES mailboxes(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL DEFAULT 0,
  name        TEXT NOT NULL,
  rules       TEXT NOT NULL CHECK (json_valid(rules)),
  actions     TEXT NOT NULL CHECK (json_valid(actions)),
  created_at  INTEGER NOT NULL
);
CREATE INDEX mail_filter_sets_box ON mail_filter_sets(user_id, mailbox_id, position);
INSERT INTO mail_filter_sets(user_id, mailbox_id, position, name, rules, actions, created_at)
  SELECT user_id, mailbox_id, id, name,
    json_array(json_object('part', CASE field WHEN 'header' THEN 'header:' || header ELSE field END, 'op', op, 'value', value)),
    json_array(json_object('do', CASE action WHEN 'move' THEN 'folder' ELSE action END, 'target', target), json_object('do', 'stop')),
    created_at FROM mail_filters;
DROP TABLE mail_filters;

ALTER TABLE mail_autoresponders ADD COLUMN interval_hours INTEGER NOT NULL DEFAULT 24;
ALTER TABLE mail_autoresponders ADD COLUMN html INTEGER NOT NULL DEFAULT 0;
UPDATE mail_autoresponders SET interval_hours = interval_days * 24;

ALTER TABLE mailing_lists ADD COLUMN private INTEGER NOT NULL DEFAULT 0;

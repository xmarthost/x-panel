-- Feature Manager: which functions of the user panel an account may use.
-- "off" holds the functions switched off (JSON). The list "disabled" applies
-- to every account on top of its own list.
CREATE TABLE feature_lists (
  name TEXT PRIMARY KEY,
  owner_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
  off TEXT NOT NULL DEFAULT '[]',
  updated_at INTEGER NOT NULL DEFAULT 0
);
INSERT INTO feature_lists(name) VALUES('default'),('disabled');
ALTER TABLE packages ADD COLUMN feature_list TEXT NOT NULL DEFAULT 'default';

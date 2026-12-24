-- Security policies of the panel login (additive only).
-- password_changed_at: 0 = unknown, the creation time counts.
ALTER TABLE users ADD COLUMN password_changed_at INTEGER NOT NULL DEFAULT 0;
CREATE TRIGGER users_password_time AFTER UPDATE OF password_hash ON users WHEN NEW.password_hash<>OLD.password_hash
BEGIN
  UPDATE users SET password_changed_at=unixepoch() WHERE id=NEW.id;
END;
-- Questions asked when somebody logs in from an address that is not known yet.
CREATE TABLE security_questions (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  n INTEGER NOT NULL,
  question TEXT NOT NULL,
  answer_hash TEXT NOT NULL,
  PRIMARY KEY (user_id, n)
);
CREATE TABLE known_ips (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ip TEXT NOT NULL,
  added_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, ip)
);

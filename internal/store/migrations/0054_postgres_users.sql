-- PostgreSQL logins of their own: until now a database and its login shared
-- one name. The old pairs become a login with a grant on its database.
CREATE TABLE pg_users (
  id         INTEGER PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);
CREATE INDEX pg_users_user ON pg_users(user_id);
CREATE TABLE pg_grants (
  db_id     INTEGER NOT NULL REFERENCES pg_databases(id) ON DELETE CASCADE,
  pguser_id INTEGER NOT NULL REFERENCES pg_users(id) ON DELETE CASCADE,
  PRIMARY KEY (db_id, pguser_id)
);
INSERT INTO pg_users(user_id, name, created_at) SELECT user_id, name, created_at FROM pg_databases;
INSERT INTO pg_grants(db_id, pguser_id) SELECT d.id, u.id FROM pg_databases d JOIN pg_users u ON u.name = d.name;

-- Web Disk over plain HTTP (port 2077) for clients that cannot use SSL: the
-- login proves with a digest that it knows the password. ha1 only counts while
-- hash is still the password hash of the login.
CREATE TABLE webdisk_digest (
  login   TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ha1     TEXT NOT NULL,
  hash    TEXT NOT NULL
) WITHOUT ROWID;

-- NGINX Manager: accounts whose cache differs from the default of the server
CREATE TABLE account_web_cache (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  enabled INTEGER NOT NULL
);

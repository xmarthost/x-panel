-- IP Functions: reserved addresses, IPv6 ranges and the IPv6 address of an account.
CREATE TABLE IF NOT EXISTS reserved_ips (
  ip     TEXT PRIMARY KEY,
  reason TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS ip6_ranges (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL UNIQUE,
  cidr       TEXT NOT NULL UNIQUE,
  reserved   INTEGER NOT NULL DEFAULT 0 CHECK (reserved IN (0,1)),
  note       TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0
);

-- range_id NULL = the address shared by the whole server
CREATE TABLE IF NOT EXISTS account_ip6 (
  user_id  INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  range_id INTEGER REFERENCES ip6_ranges(id),
  ip       TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS account_ip6_own ON account_ip6(ip) WHERE range_id IS NOT NULL;

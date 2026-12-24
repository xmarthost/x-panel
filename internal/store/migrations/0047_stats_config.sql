-- Statistics programs switched on for a domain although the server's default is off.
CREATE TABLE stats_on (
  domain TEXT NOT NULL,
  program TEXT NOT NULL,
  PRIMARY KEY(domain, program)
);

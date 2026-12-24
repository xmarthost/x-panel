-- Daily Process Log: what the processes of each user needed, sampled every
-- five minutes. Sums; divided by the samples of the day they are averages.
CREATE TABLE process_days (
  day     TEXT PRIMARY KEY,
  samples INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE process_log (
  day   TEXT NOT NULL,
  user  TEXT NOT NULL,
  cpu   REAL NOT NULL DEFAULT 0,
  mem   REAL NOT NULL DEFAULT 0,
  procs INTEGER NOT NULL DEFAULT 0,
  top   TEXT NOT NULL DEFAULT '[]', -- the three hungriest: [{"cpu","command"}]
  PRIMARY KEY (day, user)
);

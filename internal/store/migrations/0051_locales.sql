-- Languages added by the administrator, and changed texts of any language
CREATE TABLE locales (
  code TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  base TEXT NOT NULL, -- shipped language that supplies every text not changed
  dir TEXT NOT NULL DEFAULT 'ltr',
  numbers TEXT NOT NULL DEFAULT '' -- language tag whose number and date format is used
);
CREATE TABLE locale_phrases (
  locale TEXT NOT NULL,
  key TEXT NOT NULL,
  value TEXT NOT NULL,
  PRIMARY KEY (locale, key)
) WITHOUT ROWID;

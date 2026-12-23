-- Security token in the panel address (/xpsess0123456789/...). Sessions made
-- before this migration have none and must log in again.
ALTER TABLE sessions ADD COLUMN url_token TEXT NOT NULL DEFAULT '';

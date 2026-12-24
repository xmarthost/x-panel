-- An account may edit a DNS zone of the server that was added for it (Add a DNS Zone).
ALTER TABLE domains ADD COLUMN zone_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX domains_zone_user ON domains(zone_user_id) WHERE zone_user_id IS NOT NULL;

-- Reseller Center: privileges (NULL = not chosen yet, see api/privileges.go),
-- limits that count what is used instead of what is promised, a list of
-- packages with a number of accounts for each, IP addresses, name servers.
ALTER TABLE reseller_limits ADD COLUMN privs TEXT;
ALTER TABLE reseller_limits ADD COLUMN disk_over INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reseller_limits ADD COLUMN bandwidth_over INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reseller_limits ADD COLUMN packages_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reseller_limits ADD COLUMN package_counts TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(package_counts));
ALTER TABLE reseller_limits ADD COLUMN ips_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE reseller_limits ADD COLUMN ips TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(ips));
ALTER TABLE reseller_limits ADD COLUMN main_ip TEXT NOT NULL DEFAULT '';
ALTER TABLE reseller_limits ADD COLUMN nameservers TEXT NOT NULL DEFAULT '';
UPDATE reseller_limits SET packages_on=1 WHERE allowed_packages<>'[]';
-- An account on the shared address of its reseller: more than one may have it.
ALTER TABLE account_ips ADD COLUMN shared INTEGER NOT NULL DEFAULT 0;
-- Named sets of privileges.
CREATE TABLE privilege_lists (
  name  TEXT PRIMARY KEY,
  privs TEXT NOT NULL CHECK (json_valid(privs))
);
-- Tokens of the administration panel carry privileges (JSON list) instead of
-- permissions. NULL = a token with permissions.
ALTER TABLE api_tokens ADD COLUMN privs TEXT;

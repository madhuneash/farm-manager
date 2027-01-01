-- Customers' details are encrypted (internal/vault, docs/SHOP.md). The columns stay where they were and hold encrypted
-- text once the shop has opened its key; what was there before is encrypted then, all at once.
CREATE TABLE shop_vault (                             -- one row once everything is encrypted
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  key_id   TEXT NOT NULL,                             -- which master key; the key itself is never in the database
  tidied   INTEGER NOT NULL DEFAULT 0,                -- the unencrypted remains were wiped from the file
  saved_ms INTEGER                                    -- the owner says they wrote the recovery key down
);
CREATE TABLE shop_keys (                              -- a data key for each customer, encrypted with the master key
  owner   TEXT PRIMARY KEY,                           -- a customer's id, or "farm:" and the farm's id for people without an account
  farm_id TEXT NOT NULL,
  wrapped TEXT NOT NULL
);
ALTER TABLE shop_customers ADD COLUMN email_find TEXT NOT NULL DEFAULT '';  -- a keyed fingerprint to find an email by
ALTER TABLE shop_customers ADD COLUMN deleted_ms INTEGER;                   -- they deleted their account; only orders still point here
DROP INDEX shop_customers_email;
CREATE UNIQUE INDEX shop_customers_find ON shop_customers(farm_id, email_find) WHERE email_find <> '';
ALTER TABLE shop_waitlist ADD COLUMN email_find TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX shop_waitlist_find ON shop_waitlist(listing_id, email_find) WHERE email_find <> '';
ALTER TABLE shop_emails ADD COLUMN customer_id TEXT NOT NULL DEFAULT '';    -- whose key it is encrypted with; '' = the farm's
CREATE INDEX shop_emails_customer ON shop_emails(customer_id);
CREATE INDEX shop_orders_old ON shop_orders(farm_id, status, status_ms);

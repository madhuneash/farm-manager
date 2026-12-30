-- The farm's website shop. These tables stay on the computer that runs the shop: they don't sync to phones,
-- and customers are kept apart from the farm's own users. Times ending _ms are Unix milliseconds.

CREATE TABLE shop_settings (
    farm_id       TEXT PRIMARY KEY REFERENCES farms(id),
    open          INTEGER NOT NULL DEFAULT 0,
    name          TEXT NOT NULL DEFAULT '',
    data          TEXT NOT NULL DEFAULT '{}',        -- contact, policies, tax, thresholds (shop.Settings)
    invoice_no    INTEGER NOT NULL DEFAULT 0,
    order_no      INTEGER NOT NULL DEFAULT 1000,
    lock_no       INTEGER NOT NULL DEFAULT 0         -- written first in every stock transaction, to take the write lock
);

-- A pool is one thing in stock, in whole base units (pieces, grams, millilitres). Several listings can share one.
CREATE TABLE shop_pools (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    kind       TEXT NOT NULL CHECK (kind IN ('animal','batch','propagation','houseplant','store','eggs','milk','crop','honey','manual')),
    source_id  TEXT NOT NULL DEFAULT '',             -- the animal, batch, plot ...; a species for eggs and milk
    product    TEXT NOT NULL DEFAULT '',             -- the crop id, when a plot has several
    unit       TEXT NOT NULL CHECK (unit IN ('piece','g','ml')),
    shelf_days INTEGER NOT NULL DEFAULT 0 CHECK (shelf_days >= 0),   -- 0 = doesn't spoil
    since      TEXT NOT NULL,                        -- farm records from this day on count
    limit_base INTEGER CHECK (limit_base >= 0),      -- for things counted on the farm: at most this many are for sale
    created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX shop_pools_source ON shop_pools(farm_id, kind, source_id, product) WHERE kind <> 'manual';

CREATE TABLE shop_stock_moves (                      -- changes made by hand
    id       TEXT PRIMARY KEY,
    farm_id  TEXT NOT NULL,
    pool_id  TEXT NOT NULL REFERENCES shop_pools(id),
    qty_base INTEGER NOT NULL,
    date     TEXT NOT NULL,
    note     TEXT NOT NULL DEFAULT '',
    user_id  TEXT NOT NULL,
    at_ms    INTEGER NOT NULL
);
CREATE INDEX shop_stock_moves_pool ON shop_stock_moves(pool_id);

CREATE TABLE shop_listings (
    id            TEXT PRIMARY KEY,
    farm_id       TEXT NOT NULL REFERENCES farms(id),
    slug          TEXT NOT NULL,
    title         TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    care          TEXT NOT NULL DEFAULT '',
    category      TEXT NOT NULL,
    unit_label    TEXT NOT NULL DEFAULT 'each',      -- what one costs: "500 g", "dozen", "each"
    price_minor   INTEGER CHECK (price_minor > 0),   -- NULL = the farm's selling price
    deposit_minor INTEGER NOT NULL DEFAULT 0 CHECK (deposit_minor >= 0),
    tax_bp        INTEGER NOT NULL DEFAULT 0 CHECK (tax_bp BETWEEN 0 AND 5000),  -- 5% = 500, included in the price
    hsn           TEXT NOT NULL DEFAULT '',
    max_per_cart  INTEGER NOT NULL DEFAULT 10 CHECK (max_per_cart BETWEEN 1 AND 1000),
    status        TEXT NOT NULL DEFAULT 'live' CHECK (status IN ('live','paused','removed')),
    preorder_on   TEXT NOT NULL DEFAULT '',          -- YYYY-MM-DD it should be ready; '' = sold from stock
    subject_type  TEXT NOT NULL DEFAULT '',          -- the farm page it was published from
    subject_id    TEXT NOT NULL DEFAULT '',
    reserved_note TEXT NOT NULL DEFAULT '',          -- set by hand: kept for someone, not for sale
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    UNIQUE (farm_id, slug)
);
CREATE INDEX shop_listings_subject ON shop_listings(farm_id, subject_type, subject_id);

CREATE TABLE shop_listing_parts (
    listing_id TEXT NOT NULL REFERENCES shop_listings(id),
    pool_id    TEXT NOT NULL REFERENCES shop_pools(id),
    qty_base   INTEGER NOT NULL CHECK (qty_base > 0),
    PRIMARY KEY (listing_id, pool_id)
);

CREATE TABLE shop_photos (
    id         TEXT PRIMARY KEY,
    listing_id TEXT NOT NULL REFERENCES shop_listings(id),
    data       BLOB NOT NULL,                        -- JPEG, saved again here so it carries no place or camera details
    pos        INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX shop_photos_listing ON shop_photos(listing_id, pos);

CREATE TABLE shop_customers (
    id             TEXT PRIMARY KEY,
    farm_id        TEXT NOT NULL REFERENCES farms(id),
    email          TEXT NOT NULL DEFAULT '' COLLATE NOCASE,   -- '' until an Instagram customer gives one
    email_verified INTEGER NOT NULL DEFAULT 0,
    name           TEXT NOT NULL DEFAULT '',
    phone          TEXT NOT NULL DEFAULT '',
    password_hash  TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL
);
CREATE UNIQUE INDEX shop_customers_email ON shop_customers(farm_id, email) WHERE email <> '';

CREATE TABLE shop_identities (
    provider    TEXT NOT NULL CHECK (provider IN ('google','instagram')),
    subject     TEXT NOT NULL,
    farm_id     TEXT NOT NULL,
    customer_id TEXT NOT NULL REFERENCES shop_customers(id),
    PRIMARY KEY (provider, subject, farm_id)
);

CREATE TABLE shop_sessions (
    token_hash  TEXT PRIMARY KEY,
    customer_id TEXT NOT NULL REFERENCES shop_customers(id),
    expires_ms  INTEGER NOT NULL
);

CREATE TABLE shop_resets (
    token_hash  TEXT PRIMARY KEY,
    customer_id TEXT NOT NULL REFERENCES shop_customers(id),
    expires_ms  INTEGER NOT NULL,
    used        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE shop_addresses (
    customer_id TEXT PRIMARY KEY REFERENCES shop_customers(id),
    line1       TEXT NOT NULL,
    line2       TEXT NOT NULL DEFAULT '',
    city        TEXT NOT NULL,
    region      TEXT NOT NULL DEFAULT '',
    postcode    TEXT NOT NULL
);

CREATE TABLE shop_carts (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    token_hash  TEXT NOT NULL UNIQUE,
    customer_id TEXT REFERENCES shop_customers(id),
    seen_ms     INTEGER NOT NULL
);
CREATE INDEX shop_carts_customer ON shop_carts(customer_id);

CREATE TABLE shop_cart_items (
    id         TEXT PRIMARY KEY,
    cart_id    TEXT NOT NULL REFERENCES shop_carts(id),
    listing_id TEXT NOT NULL REFERENCES shop_listings(id),
    qty        INTEGER NOT NULL CHECK (qty > 0),
    expires_ms INTEGER NOT NULL,                     -- the hold is over from this moment; the item stays in the cart
    swept      INTEGER NOT NULL DEFAULT 0,           -- the end of the hold has been dealt with
    UNIQUE (cart_id, listing_id)
);
CREATE INDEX shop_cart_items_expiry ON shop_cart_items(swept, expires_ms);

CREATE TABLE shop_holds (
    cart_item_id TEXT NOT NULL REFERENCES shop_cart_items(id) ON DELETE CASCADE,
    pool_id      TEXT NOT NULL REFERENCES shop_pools(id),
    qty_base     INTEGER NOT NULL CHECK (qty_base > 0),
    expires_ms   INTEGER NOT NULL,
    PRIMARY KEY (cart_item_id, pool_id)
);
CREATE INDEX shop_holds_pool ON shop_holds(pool_id, expires_ms);

CREATE TABLE shop_waitlist (
    id          TEXT PRIMARY KEY,
    listing_id  TEXT NOT NULL REFERENCES shop_listings(id),
    email       TEXT NOT NULL COLLATE NOCASE,
    token       TEXT NOT NULL UNIQUE,                -- for the unsubscribe link
    created_ms  INTEGER NOT NULL,
    notified_ms INTEGER                              -- told once; signing up again starts afresh
);
CREATE UNIQUE INDEX shop_waitlist_one ON shop_waitlist(listing_id, email);

CREATE TABLE shop_zones (
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL REFERENCES farms(id),
    category   TEXT NOT NULL DEFAULT '',             -- '' = everything except live animals
    prefixes   TEXT NOT NULL,                        -- postcodes or their beginnings, comma separated
    fee_minor  INTEGER NOT NULL DEFAULT 0 CHECK (fee_minor >= 0),
    free_minor INTEGER NOT NULL DEFAULT 0 CHECK (free_minor >= 0)  -- no fee from this order value; 0 = always charged
);

CREATE TABLE shop_slots (
    id       TEXT PRIMARY KEY,
    farm_id  TEXT NOT NULL REFERENCES farms(id),
    mode     TEXT NOT NULL CHECK (mode IN ('delivery','pickup')),
    weekday  INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),   -- 0 = Sunday
    from_t   TEXT NOT NULL,
    to_t     TEXT NOT NULL,
    capacity INTEGER NOT NULL DEFAULT 20 CHECK (capacity > 0)
);

CREATE TABLE shop_orders (
    id              TEXT PRIMARY KEY,
    farm_id         TEXT NOT NULL REFERENCES farms(id),
    number          TEXT NOT NULL,
    trace_code      TEXT NOT NULL UNIQUE,            -- public page about where the food came from; no customer details
    customer_id     TEXT NOT NULL REFERENCES shop_customers(id),
    cart_id         TEXT NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('awaiting_payment','paid','preparing','packed','out_for_delivery','delivered','cancelled','refunded')),
    mode            TEXT NOT NULL CHECK (mode IN ('delivery','pickup')),
    name            TEXT NOT NULL,
    email           TEXT NOT NULL,
    phone           TEXT NOT NULL,
    address         TEXT NOT NULL,                   -- JSON, as it was when ordered
    slot_on         TEXT NOT NULL DEFAULT '',
    slot            TEXT NOT NULL DEFAULT '',
    note            TEXT NOT NULL DEFAULT '',
    currency        TEXT NOT NULL,
    goods_minor     INTEGER NOT NULL,
    fee_minor       INTEGER NOT NULL,
    total_minor     INTEGER NOT NULL,
    due_now_minor   INTEGER NOT NULL,                -- less than the total when a deposit reserves an animal
    paid_minor      INTEGER NOT NULL DEFAULT 0,
    refunded_minor  INTEGER NOT NULL DEFAULT 0,
    courier         TEXT NOT NULL DEFAULT '',
    tracking        TEXT NOT NULL DEFAULT '',
    checked_by      TEXT NOT NULL DEFAULT '',        -- who passed the animals fit to go
    fee_order_id    TEXT NOT NULL DEFAULT '',        -- the farm order holding the delivery fee
    test            INTEGER NOT NULL DEFAULT 0,      -- paid with the test payment page
    created_ms      INTEGER NOT NULL,
    status_ms       INTEGER NOT NULL,
    followed_up     INTEGER NOT NULL DEFAULT 0,
    UNIQUE (farm_id, number)
);
CREATE INDEX shop_orders_status ON shop_orders(farm_id, status, status_ms);
CREATE INDEX shop_orders_customer ON shop_orders(customer_id);

CREATE TABLE shop_order_items (
    id            TEXT PRIMARY KEY,
    order_id      TEXT NOT NULL REFERENCES shop_orders(id),
    listing_id    TEXT NOT NULL REFERENCES shop_listings(id),
    cart_item_id  TEXT NOT NULL,
    title         TEXT NOT NULL,
    category      TEXT NOT NULL,
    unit_label    TEXT NOT NULL,
    qty           INTEGER NOT NULL CHECK (qty > 0),
    price_minor   INTEGER NOT NULL,
    deposit_minor INTEGER NOT NULL DEFAULT 0,
    tax_bp        INTEGER NOT NULL DEFAULT 0,
    hsn           TEXT NOT NULL DEFAULT '',
    preorder_on   TEXT NOT NULL DEFAULT '',
    origin        TEXT NOT NULL DEFAULT '[]',        -- JSON facts from the farm's records, as they were when sold
    farm_order_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX shop_order_items_order ON shop_order_items(order_id);

-- Stock that left a pool because it was sold. "applied" once the farm's own record shows it gone.
CREATE TABLE shop_sales (
    id            TEXT PRIMARY KEY,
    order_item_id TEXT NOT NULL REFERENCES shop_order_items(id),
    pool_id       TEXT NOT NULL REFERENCES shop_pools(id),
    qty_base      INTEGER NOT NULL CHECK (qty_base > 0),
    date          TEXT NOT NULL,
    applied       INTEGER NOT NULL DEFAULT 0,
    returned      INTEGER NOT NULL DEFAULT 0,
    apply_error   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX shop_sales_pool ON shop_sales(pool_id, returned, applied);
CREATE INDEX shop_sales_item ON shop_sales(order_item_id);

CREATE TABLE shop_order_events (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    order_id TEXT NOT NULL REFERENCES shop_orders(id),
    at_ms    INTEGER NOT NULL,
    actor    TEXT NOT NULL,                          -- customer, agent, payment, or a farm user's name
    kind     TEXT NOT NULL,                          -- status, payment, webhook, email, invoice, note, stock, refund, alert
    status   TEXT NOT NULL DEFAULT '',
    note     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX shop_order_events_order ON shop_order_events(order_id, id);

CREATE TABLE shop_payments (
    id           TEXT PRIMARY KEY,
    order_id     TEXT NOT NULL REFERENCES shop_orders(id),
    provider     TEXT NOT NULL,
    provider_ref TEXT NOT NULL,                      -- the provider's order or session
    payment_ref  TEXT NOT NULL DEFAULT '',
    method       TEXT NOT NULL DEFAULT '',
    amount_minor INTEGER NOT NULL,
    status       TEXT NOT NULL DEFAULT 'started' CHECK (status IN ('started','paid','failed','refund_due','refunded')),
    created_ms   INTEGER NOT NULL,
    UNIQUE (provider, provider_ref)
);
CREATE INDEX shop_payments_order ON shop_payments(order_id);

CREATE TABLE shop_refunds (
    id           TEXT PRIMARY KEY,                   -- also the provider's idempotency key
    payment_id   TEXT NOT NULL REFERENCES shop_payments(id),
    order_id     TEXT NOT NULL,
    amount_minor INTEGER NOT NULL CHECK (amount_minor > 0),
    reason       TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'due' CHECK (status IN ('due','done')),
    provider_ref TEXT NOT NULL DEFAULT '',
    error        TEXT NOT NULL DEFAULT '',
    tries        INTEGER NOT NULL DEFAULT 0,
    created_ms   INTEGER NOT NULL
);

CREATE TABLE shop_webhook_events (                   -- each provider event is handled once
    provider TEXT NOT NULL,
    event_id TEXT NOT NULL,
    at_ms    INTEGER NOT NULL,
    PRIMARY KEY (provider, event_id)
);

CREATE TABLE shop_invoices (
    order_id  TEXT PRIMARY KEY REFERENCES shop_orders(id),
    farm_id   TEXT NOT NULL,
    number    TEXT NOT NULL,
    issued_on TEXT NOT NULL,
    UNIQUE (farm_id, number)
);

-- Repeating milk and vegetable orders. Nothing uses this yet: it is ready for when they are switched on.
CREATE TABLE shop_subscriptions (
    id          TEXT PRIMARY KEY,
    farm_id     TEXT NOT NULL REFERENCES farms(id),
    customer_id TEXT NOT NULL REFERENCES shop_customers(id),
    listing_id  TEXT NOT NULL REFERENCES shop_listings(id),
    qty         INTEGER NOT NULL CHECK (qty > 0),
    weekdays    TEXT NOT NULL,                       -- "1,3,5"
    slot_id     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused','ended')),
    starts_on   TEXT NOT NULL,
    next_on     TEXT NOT NULL
);

CREATE TABLE shop_emails (                           -- the outbox: written with the change it tells of, sent by the agent
    id         TEXT PRIMARY KEY,
    farm_id    TEXT NOT NULL,
    order_id   TEXT NOT NULL DEFAULT '',
    recipient  TEXT NOT NULL,
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    invoice    INTEGER NOT NULL DEFAULT 0,           -- attach the order's invoice
    status     TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sent','failed')),
    tries      INTEGER NOT NULL DEFAULT 0,
    next_ms    INTEGER NOT NULL DEFAULT 0,
    error      TEXT NOT NULL DEFAULT '',
    created_ms INTEGER NOT NULL
);
CREATE INDEX shop_emails_queue ON shop_emails(status, next_ms);

CREATE TABLE shop_alerts (
    key         TEXT NOT NULL,                       -- one open alert for each problem
    farm_id     TEXT NOT NULL,
    order_id    TEXT NOT NULL DEFAULT '',
    listing_id  TEXT NOT NULL DEFAULT '',
    level       TEXT NOT NULL DEFAULT 'warn',
    title       TEXT NOT NULL,
    detail      TEXT NOT NULL DEFAULT '',
    first_ms    INTEGER NOT NULL,
    resolved_ms INTEGER,
    PRIMARY KEY (farm_id, key)
);

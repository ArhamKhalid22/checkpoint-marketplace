CREATE TABLE IF NOT EXISTS products (
    slug TEXT PRIMARY KEY, title TEXT NOT NULL, platform TEXT NOT NULL, genre TEXT NOT NULL,
    edition TEXT NOT NULL, description TEXT NOT NULL, image TEXT NOT NULL,
    retail_cents INTEGER NOT NULL CHECK (retail_cents > 0),
    popularity INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sellers (
    id TEXT PRIMARY KEY, name TEXT NOT NULL, rating INTEGER NOT NULL CHECK (rating BETWEEN 0 AND 100),
    sales INTEGER NOT NULL CHECK (sales >= 0)
);
CREATE TABLE IF NOT EXISTS offers (
    id TEXT PRIMARY KEY, product_slug TEXT NOT NULL REFERENCES products(slug),
    seller_id TEXT NOT NULL REFERENCES sellers(id), region TEXT NOT NULL CHECK(region IN ('GLOBAL','EU','NA','UK')),
    base_cents INTEGER NOT NULL CHECK (base_cents > 0), fee_cents INTEGER NOT NULL CHECK (fee_cents >= 0)
);
CREATE INDEX IF NOT EXISTS offers_by_product ON offers(product_slug);
CREATE TABLE IF NOT EXISTS home_campaigns (
    id INTEGER PRIMARY KEY CHECK(id = 1), product_slug TEXT NOT NULL REFERENCES products(slug),
    eyebrow TEXT NOT NULL, headline TEXT NOT NULL, description TEXT NOT NULL,
    image TEXT NOT NULL, cta TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS home_collections (
    id TEXT PRIMARY KEY, title TEXT NOT NULL, description TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE, password_hash BLOB NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
    token_hash BLOB PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_by_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS orders (
    id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), request_key TEXT NOT NULL,
    request_hash BLOB NOT NULL, quote_nonce TEXT NOT NULL, created_at INTEGER NOT NULL, region TEXT NOT NULL,
    total_cents INTEGER NOT NULL CHECK (total_cents > 0),
    UNIQUE(user_id, request_key), UNIQUE(user_id, quote_nonce)
);
CREATE INDEX IF NOT EXISTS orders_by_user_date ON orders(user_id, created_at DESC);
CREATE TABLE IF NOT EXISTS inventory_keys (
    id INTEGER PRIMARY KEY, offer_id TEXT NOT NULL REFERENCES offers(id), code TEXT NOT NULL UNIQUE,
    order_id TEXT REFERENCES orders(id), UNIQUE(id, order_id)
);
CREATE INDEX IF NOT EXISTS available_keys_by_offer ON inventory_keys(offer_id, id) WHERE order_id IS NULL;
CREATE TABLE IF NOT EXISTS order_items (
    order_id TEXT NOT NULL REFERENCES orders(id), offer_id TEXT NOT NULL REFERENCES offers(id),
    key_id INTEGER NOT NULL UNIQUE, product_slug TEXT NOT NULL, title TEXT NOT NULL,
    seller TEXT NOT NULL, platform TEXT NOT NULL, region TEXT NOT NULL, image TEXT NOT NULL,
    base_cents INTEGER NOT NULL, fee_cents INTEGER NOT NULL, position INTEGER NOT NULL CHECK(position >= 0),
    UNIQUE(order_id, position),
    PRIMARY KEY (order_id, offer_id), FOREIGN KEY (key_id, order_id) REFERENCES inventory_keys(id, order_id)
);

CREATE TABLE merchant_applications (
 user_id text PRIMARY KEY REFERENCES users(id), legal_name text NOT NULL,
 country text NOT NULL, business_type text NOT NULL CHECK(business_type IN ('company','individual')),
 evidence_ref text NOT NULL, account text UNIQUE, seller_id text UNIQUE REFERENCES sellers(id),
 decision text NOT NULL DEFAULT 'pending' CHECK(decision IN ('pending','approved','rejected','suspended')),
 reviewed_by text REFERENCES users(id), reviewed_at bigint, checked_at bigint, enabled boolean NOT NULL DEFAULT false
);
CREATE TABLE sandbox_payments (
 id text PRIMARY KEY, user_id text NOT NULL REFERENCES users(id), cart_id text NOT NULL,
 session_id text NOT NULL UNIQUE, account text NOT NULL, amount bigint NOT NULL CHECK(amount>0),
 currency text NOT NULL DEFAULT 'eur' CHECK(currency='eur'), quote jsonb NOT NULL, basket jsonb NOT NULL,
 status text NOT NULL CHECK(status IN ('pending','paid','expired','failed')),
 created bigint NOT NULL, checkout_url text, intent text UNIQUE, order_id text UNIQUE REFERENCES orders(id),
 refunded bigint NOT NULL DEFAULT 0 CHECK(refunded BETWEEN 0 AND amount), dispute text,
 CHECK ((status='paid')=(order_id IS NOT NULL))
);
CREATE UNIQUE INDEX one_payment_per_cart ON sandbox_payments(user_id,cart_id) WHERE status IN ('pending','paid');
CREATE INDEX buyer_payments ON sandbox_payments(user_id,created DESC);
ALTER TABLE inventory_keys ADD COLUMN hold text REFERENCES sandbox_payments(id);
CREATE UNIQUE INDEX reserved_offer ON inventory_keys(hold,offer_id) WHERE hold IS NOT NULL;
CREATE TABLE stripe_events(event_id text PRIMARY KEY, payment_id text REFERENCES sandbox_payments(id),
 kind text NOT NULL, event_time bigint NOT NULL, received bigint NOT NULL);
CREATE TABLE sandbox_shares(payment_id text REFERENCES sandbox_payments(id),seller_id text REFERENCES sellers(id),
 base_cents bigint NOT NULL, listed_fee_cents bigint NOT NULL, PRIMARY KEY(payment_id,seller_id));

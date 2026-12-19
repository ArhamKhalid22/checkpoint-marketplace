ALTER TABLE sandbox_payments ADD COLUMN merchant_name text;

-- A single in-flight refund per payment. Stripe webhooks are authoritative
-- for the cumulative amount. A provider response alone cannot mark it paid.
CREATE TABLE sandbox_refund_requests (
  request_id text PRIMARY KEY,
  payment_id text NOT NULL REFERENCES sandbox_payments(id),
  requested_by text NOT NULL REFERENCES users(id),
  requested_at bigint NOT NULL,
  amount bigint NOT NULL CHECK (amount>0),
  target_total bigint NOT NULL CHECK (target_total>=amount),
  provider_id text NOT NULL UNIQUE,
  UNIQUE (payment_id,target_total)
);

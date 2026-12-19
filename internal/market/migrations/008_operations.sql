CREATE TABLE tickets(
 id text PRIMARY KEY, user_id text NOT NULL REFERENCES users(id), order_id text REFERENCES orders(id),
 category text NOT NULL, status text NOT NULL DEFAULT 'open' CHECK(status IN ('open','pending','resolved','closed')),
 priority text NOT NULL DEFAULT 'normal' CHECK(priority IN ('normal','high','urgent')),
 assigned text REFERENCES users(id), created bigint NOT NULL, updated bigint NOT NULL
);
CREATE INDEX tickets_by_owner ON tickets(user_id,updated DESC);
CREATE TABLE ticket_messages(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,ticket text NOT NULL REFERENCES tickets(id),
 author text NOT NULL REFERENCES users(id), staff boolean NOT NULL, internal boolean NOT NULL,
 body text NOT NULL, created bigint NOT NULL
);
CREATE INDEX messages_by_ticket ON ticket_messages(ticket,id);
CREATE TABLE batch_reviews(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 offer_id text NOT NULL REFERENCES offers(id), batch text NOT NULL, evidence_ref text NOT NULL, supplier_label text,
 decision text NOT NULL CHECK(decision IN ('verified','rejected')), reviewer text NOT NULL REFERENCES users(id),
 checked bigint NOT NULL, valid_until bigint NOT NULL,
 countries text[] NOT NULL, accounts text[] NOT NULL
);
ALTER TABLE inventory_keys ADD COLUMN review_id bigint REFERENCES batch_reviews(id);
ALTER TABLE order_items ADD COLUMN review_id bigint REFERENCES batch_reviews(id);

-- The denominator is eligible quoted carts, not estimated traffic.
CREATE TABLE quoted_carts(
 buyer text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 revision text NOT NULL, started bigint NOT NULL, PRIMARY KEY(buyer,revision)
);
CREATE INDEX quotes_by_date ON quoted_carts(started);
CREATE TABLE sale_costs(
 order_id text PRIMARY KEY REFERENCES orders(id), variable_cents integer NOT NULL CHECK(variable_cents>=0)
);
CREATE TABLE price_rules(
 offer text PRIMARY KEY REFERENCES offers(id), cost integer NOT NULL CHECK(cost>=0),
 low integer NOT NULL, high integer NOT NULL, enabled boolean NOT NULL DEFAULT false,
 editor text NOT NULL REFERENCES users(id), changed bigint NOT NULL,
 CHECK(low>=cost AND low>0 AND high>=low AND high<=100000)
);
CREATE TABLE price_edits(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 offer text NOT NULL REFERENCES offers(id), editor text NOT NULL REFERENCES users(id),
 old_base integer NOT NULL, new_base integer NOT NULL, changed bigint NOT NULL
);
CREATE INDEX price_last_edit ON price_edits(offer,changed DESC);

-- Compare the same activation label only. Never chase lower prices across territories.
CREATE VIEW seller_pricing AS
 SELECT o.id,o.seller_id,o.product_slug,o.region,o.base_cents,o.fee_cents,r.cost,r.low,r.high,
 r.enabled,r.editor,competitor.total,
 CASE WHEN competitor.total IS NOT NULL AND r.offer IS NOT NULL THEN
 greatest(r.low,o.base_cents-o.base_cents/20,
 least(r.high,o.base_cents+o.base_cents/20,competitor.total-o.fee_cents)) END AS proposal
 FROM offers o LEFT JOIN price_rules r ON r.offer=o.id
 LEFT JOIN LATERAL (
  SELECT min(c.base_cents+c.fee_cents) AS total FROM offers c
  WHERE c.product_slug=o.product_slug AND c.region=o.region AND c.seller_id<>o.seller_id
   AND EXISTS(SELECT 1 FROM eligible_inventory k WHERE k.offer_id=c.id AND k.hold IS NULL)
 ) competitor ON true;
CREATE INDEX sales_by_offer ON order_items(offer_id,order_id);
CREATE INDEX orders_recent ON orders(created_at);

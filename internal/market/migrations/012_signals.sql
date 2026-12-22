-- A product watch follows an activation market. Global offers compete in each market.
CREATE VIEW regional_stock AS
 SELECT o.id, o.product_slug AS slug, o.seller_id, r.region, o.base_cents+o.fee_cents AS total,
        count(*) AS stock,
        bool_or(s.verification_status='verified' AND a.decision='approved' AND a.enabled AND a.checked_at>extract(epoch FROM statement_timestamp())-86400 AND
         k.review_id IS NOT NULL AND br.decision='verified' AND br.valid_until>extract(epoch FROM statement_timestamp())
         AND br.offer_id=o.id AND br.batch=k.batch_reference) IS TRUE AS reviewed
 FROM offers o JOIN sellers s ON s.id=o.seller_id
 LEFT JOIN merchant_applications a ON a.seller_id=s.id
 JOIN eligible_inventory k ON k.offer_id=o.id AND k.hold IS NULL
 LEFT JOIN batch_reviews br ON br.id=k.review_id
 CROSS JOIN (VALUES ('EU'),('NA'),('UK')) r(region)
 WHERE o.region IN ('GLOBAL',r.region)
 GROUP BY o.id,r.region;

CREATE VIEW regional_floor AS
 SELECT p.slug,r.region,min(v.total) AS total,min(v.total) FILTER(WHERE v.reviewed) AS reviewed,
 (array_agg(v.id ORDER BY v.total,v.id) FILTER(WHERE v.reviewed))[1] AS match_offer
 FROM products p CROSS JOIN (VALUES ('EU'),('NA'),('UK')) r(region)
 LEFT JOIN regional_stock v ON v.slug=p.slug AND v.region=r.region
 GROUP BY p.slug,r.region;

CREATE TABLE price_points(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 slug text NOT NULL REFERENCES products(slug), region text NOT NULL,
 observed bigint NOT NULL, total integer CHECK(total>0)
);
CREATE INDEX price_points_latest ON price_points(slug,region,id DESC);
CREATE TABLE watches(
 buyer text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 slug text NOT NULL REFERENCES products(slug), region text NOT NULL CHECK(region IN ('EU','UK','NA')),
 target integer CHECK(target BETWEEN 1 AND 100000), request_until bigint,
 matched boolean NOT NULL DEFAULT false, updated bigint NOT NULL,
 CHECK(request_until IS NULL OR target IS NOT NULL),
 PRIMARY KEY(buyer,slug,region)
);
CREATE INDEX watches_demand ON watches(slug,region,request_until) WHERE request_until IS NOT NULL;
CREATE TABLE price_alerts(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 buyer text NOT NULL, slug text NOT NULL, region text NOT NULL,
 total integer NOT NULL, target integer NOT NULL, requested boolean NOT NULL,
 created bigint NOT NULL, seen boolean NOT NULL DEFAULT false,
 FOREIGN KEY(buyer,slug,region) REFERENCES watches ON DELETE CASCADE
);
CREATE INDEX price_inbox ON price_alerts(buyer,id DESC);

-- Only independent, reconciled, non-demo imports may populate this table.
-- The application exposes no write route. Fixtures, seeded counters and sandbox events do not qualify.
CREATE TABLE seller_outcomes(
 source_ref text PRIMARY KEY, seller_id text NOT NULL REFERENCES sellers(id),
 occurred bigint NOT NULL, fulfilled boolean NOT NULL, disputed boolean NOT NULL,
 on_time boolean NOT NULL CHECK(NOT on_time OR fulfilled)
);
CREATE INDEX outcomes_window ON seller_outcomes(seller_id,occurred);

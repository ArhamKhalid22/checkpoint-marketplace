CREATE TABLE creator_pages (
 owner_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 handle text UNIQUE NOT NULL, display_name text NOT NULL, introduction text NOT NULL,
 developer boolean NOT NULL, evidence_ref text NOT NULL, picks text[] NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected','suspended')),
 reviewer text REFERENCES users(id), reviewed bigint, version integer NOT NULL DEFAULT 1,
 CHECK(owner_id<>reviewer), CHECK(status<>'approved' OR (reviewer IS NOT NULL AND reviewed IS NOT NULL))
);
CREATE TABLE creator_optins (
 buyer text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 creator text NOT NULL REFERENCES creator_pages(owner_id) ON DELETE CASCADE,
 started bigint NOT NULL, ends bigint NOT NULL, picks text[] NOT NULL,
 PRIMARY KEY(buyer,started),CHECK(buyer<>creator),CHECK(ends>=started)
);
CREATE INDEX referral_owner ON creator_optins(creator,started DESC);
-- First qualifying order after opt-in. Time windows do not overlap per buyer.
CREATE VIEW credited_orders AS
 SELECT c.creator,c.buyer,c.started,(
 SELECT o.id FROM orders o WHERE o.user_id=c.buyer AND o.created_at>c.started AND o.created_at<=c.ends
 AND EXISTS(SELECT 1 FROM order_items i WHERE i.order_id=o.id AND i.product_slug=ANY(c.picks))
 ORDER BY o.created_at,o.id LIMIT 1) AS receipt FROM creator_optins c;

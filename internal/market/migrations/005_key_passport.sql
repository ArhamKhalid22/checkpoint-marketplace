ALTER TABLE sellers
    ADD COLUMN verification_status TEXT NOT NULL DEFAULT 'unrecorded'
        CHECK (verification_status IN ('unrecorded','pending','verified','rejected')),
    ADD COLUMN verified_at BIGINT,
    ADD CONSTRAINT seller_verification_timestamp
        CHECK ((verification_status = 'verified') = (verified_at IS NOT NULL));

ALTER TABLE inventory_keys
    ADD COLUMN supplier_name TEXT,
    ADD COLUMN provenance_status TEXT NOT NULL DEFAULT 'unrecorded'
        CHECK (provenance_status IN ('unrecorded','pending','verified','rejected')),
    ADD COLUMN provenance_reviewed_at BIGINT,
    ADD COLUMN batch_reference TEXT,
    ADD COLUMN delivered_at BIGINT,
    ADD CONSTRAINT inventory_provenance_timestamp
        CHECK ((provenance_status IN ('verified','rejected')) = (provenance_reviewed_at IS NOT NULL));

ALTER TABLE order_items
    ADD COLUMN seller_verification_status TEXT NOT NULL DEFAULT 'unrecorded'
        CHECK (seller_verification_status IN ('unrecorded','pending','verified','rejected')),
    ADD COLUMN seller_verified_at BIGINT,
    ADD COLUMN supplier_name TEXT,
    ADD COLUMN provenance_status TEXT NOT NULL DEFAULT 'unrecorded'
        CHECK (provenance_status IN ('unrecorded','pending','verified','rejected')),
    ADD COLUMN provenance_reviewed_at BIGINT,
    ADD COLUMN batch_reference TEXT,
    ADD COLUMN delivered_at BIGINT,
    ADD CONSTRAINT order_seller_verification_timestamp
        CHECK ((seller_verification_status = 'verified') = (seller_verified_at IS NOT NULL)),
    ADD CONSTRAINT order_provenance_timestamp
        CHECK ((provenance_status IN ('verified','rejected')) = (provenance_reviewed_at IS NOT NULL));

UPDATE inventory_keys k
SET delivered_at = o.created_at
FROM orders o
WHERE k.order_id = o.id AND k.delivered_at IS NULL;

UPDATE order_items i
SET delivered_at = o.created_at
FROM orders o
WHERE i.order_id = o.id AND i.delivered_at IS NULL;

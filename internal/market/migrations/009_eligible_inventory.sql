-- Inventory decisions are shared by catalog, compatibility, holds and delivery.
-- Keep unbatched demo inventory and pre-review legacy records usable.
CREATE VIEW eligible_inventory AS
SELECT k.id, k.offer_id, k.hold, k.batch_reference, k.review_id
FROM inventory_keys k
WHERE k.order_id IS NULL AND NOT EXISTS (
    SELECT 1 FROM offers o JOIN merchant_applications a ON o.seller_id=a.seller_id
    WHERE o.id=k.offer_id AND a.decision IN ('rejected','suspended')
) AND (
    (k.provenance_status = 'unrecorded' AND k.batch_reference IS NULL AND k.review_id IS NULL)
    OR (k.provenance_status = 'verified' AND (
        k.review_id IS NULL OR EXISTS (
            SELECT 1 FROM batch_reviews br
            WHERE br.id = k.review_id AND br.offer_id = k.offer_id AND br.batch = k.batch_reference
              AND br.decision = 'verified' AND br.valid_until > extract(epoch FROM statement_timestamp())
        )
    ))
);
CREATE INDEX inventory_by_batch ON inventory_keys (offer_id, batch_reference) WHERE order_id IS NULL;
CREATE INDEX payment_quote_nonce ON sandbox_payments(user_id, (quote->>'n'));

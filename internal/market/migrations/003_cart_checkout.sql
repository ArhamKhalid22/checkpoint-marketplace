ALTER TABLE orders ADD COLUMN cart_id TEXT;
CREATE UNIQUE INDEX orders_by_buyer_cart ON orders(user_id, cart_id) WHERE cart_id IS NOT NULL;

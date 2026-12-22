-- Keep the post-sign-in destination on the expiring, single-use browser flow.
ALTER TABLE google_flows ADD COLUMN destination text NOT NULL DEFAULT '/orders';

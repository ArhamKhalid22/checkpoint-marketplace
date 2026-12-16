CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE INDEX products_search_trigram ON products USING GIN (search_title public.gin_trgm_ops);

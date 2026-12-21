CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX subscription_by_subscriber ON subscription (subscriber_id, subscription_id DESC);

ALTER TABLE pin DROP COLUMN name_tsv;
ALTER TABLE pin ADD COLUMN name_tsv tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('russian', name), 'A') ||
    setweight(to_tsvector('russian', coalesce(description, '')), 'B')
) STORED;
CREATE INDEX idx_pin_name_fts ON pin USING gin (name_tsv) WHERE deleted_at IS NULL;
CREATE INDEX idx_pin_name_trgm ON pin USING gin (name gin_trgm_ops) WHERE deleted_at IS NULL;

ALTER TABLE desk DROP COLUMN name_tsv;
ALTER TABLE desk ADD COLUMN name_tsv tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('russian', name), 'A') ||
    setweight(to_tsvector('russian', coalesce(description, '')), 'B')
) STORED;
CREATE INDEX idx_desk_name_fts ON desk USING gin (name_tsv) WHERE deleted_at IS NULL;
CREATE INDEX idx_desk_name_trgm ON desk USING gin (name gin_trgm_ops) WHERE deleted_at IS NULL;

---- create above / drop below ----

-- pg_trgm may already be used by other objects.
DROP INDEX subscription_by_subscriber;

DROP INDEX idx_pin_name_trgm;
ALTER TABLE pin DROP COLUMN name_tsv;
ALTER TABLE pin ADD COLUMN name_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('russian', name)) STORED;
CREATE INDEX idx_pin_name_fts ON pin USING gin (name_tsv) WHERE deleted_at IS NULL;

DROP INDEX idx_desk_name_trgm;
ALTER TABLE desk DROP COLUMN name_tsv;
ALTER TABLE desk ADD COLUMN name_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('russian', name)) STORED;
CREATE INDEX idx_desk_name_fts ON desk USING gin (name_tsv) WHERE deleted_at IS NULL;

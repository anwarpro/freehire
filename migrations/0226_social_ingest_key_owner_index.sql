-- migrate: no-transaction
-- Account deletion must find an issuer's intake keys without scanning every key.
-- Concurrent creation preserves intake access while upgrading an existing database.
CREATE INDEX CONCURRENTLY IF NOT EXISTS social_ingest_keys_created_by_idx
    ON social_ingest_keys (created_by);

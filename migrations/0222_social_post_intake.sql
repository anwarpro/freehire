-- Apply before deploying social intake handlers or workers.
ALTER TABLE facebook_group_sources ADD COLUMN collection_method text NOT NULL DEFAULT 'apify'
    CHECK (collection_method IN ('apify', 'external'));

CREATE TABLE social_ingest_keys (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    token_hash text NOT NULL UNIQUE,
    token_prefix text NOT NULL,
    source_ids bigint[] NOT NULL CHECK (cardinality(source_ids) BETWEEN 1 AND 20),
    daily_limit bigint NOT NULL DEFAULT 200 CHECK (daily_limit BETWEEN 1 AND 1000),
    created_by bigint NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '30 days',
    revoked_at timestamptz
);

CREATE TABLE social_ingest_batches (
    id text PRIMARY KEY,
    key_id bigint NOT NULL REFERENCES social_ingest_keys(id),
    client_batch_id text NOT NULL CHECK (length(client_batch_id) BETWEEN 1 AND 100),
    payload_hash text NOT NULL,
    item_count bigint NOT NULL CHECK (item_count BETWEEN 1 AND 20),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (key_id, client_batch_id)
);
CREATE INDEX social_ingest_batches_daily_idx ON social_ingest_batches(key_id, created_at);

CREATE TABLE social_ingest_items (
    id text PRIMARY KEY,
    batch_id text NOT NULL REFERENCES social_ingest_batches(id),
    item_index bigint NOT NULL,
    source_id bigint NOT NULL REFERENCES facebook_group_sources(id),
    post_id text NOT NULL,
    url text NOT NULL,
    raw_text text NOT NULL,
    posted_at timestamptz,
    observed_at timestamptz NOT NULL,
    content_hash text NOT NULL,
    status text NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'processing', 'processed', 'duplicate', 'rejected', 'needs_review', 'failed')),
    duplicate_of text NOT NULL DEFAULT '',
    jobs_saved bigint NOT NULL DEFAULT 0,
    error text NOT NULL DEFAULT '',
    attempts bigint NOT NULL DEFAULT 0,
    lease_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(batch_id, item_index)
);
CREATE UNIQUE INDEX social_ingest_items_content_idx ON social_ingest_items(source_id, post_id, content_hash)
    WHERE status <> 'duplicate';
CREATE INDEX social_ingest_items_queue_idx ON social_ingest_items(created_at) WHERE status IN ('queued', 'processing');
CREATE INDEX social_ingest_items_post_idx ON social_ingest_items(source_id, post_id, observed_at);

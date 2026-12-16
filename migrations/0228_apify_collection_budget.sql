-- Apply before deploying the daily Apify collectors.
-- Reserve maximum actor charges before paid requests. Reservations survive crashes.
CREATE TABLE apify_collection_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_key text NOT NULL,
    reserved_cents bigint NOT NULL CHECK (reserved_cents BETWEEN 1 AND 50),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX apify_collection_attempts_created_idx ON apify_collection_attempts(created_at);
CREATE INDEX apify_collection_attempts_key_idx ON apify_collection_attempts(collection_key, created_at);

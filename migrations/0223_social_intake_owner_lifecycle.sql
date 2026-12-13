-- Integration keys and their receipts are owned by the account that issued them.
-- Match existing API-key account deletion without removing canonical jobs/posts.
ALTER TABLE social_ingest_keys DROP CONSTRAINT social_ingest_keys_created_by_fkey;
ALTER TABLE social_ingest_keys ADD CONSTRAINT social_ingest_keys_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE NOT VALID;

ALTER TABLE social_ingest_batches DROP CONSTRAINT social_ingest_batches_key_id_fkey;
ALTER TABLE social_ingest_batches ADD CONSTRAINT social_ingest_batches_key_id_fkey
    FOREIGN KEY (key_id) REFERENCES social_ingest_keys(id) ON DELETE CASCADE NOT VALID;

ALTER TABLE social_ingest_items DROP CONSTRAINT social_ingest_items_batch_id_fkey;
ALTER TABLE social_ingest_items ADD CONSTRAINT social_ingest_items_batch_id_fkey
    FOREIGN KEY (batch_id) REFERENCES social_ingest_batches(id) ON DELETE CASCADE NOT VALID;

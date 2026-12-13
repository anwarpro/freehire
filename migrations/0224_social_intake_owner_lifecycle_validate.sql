-- Validate in a separate transaction after installing owner-lifecycle constraints.
ALTER TABLE social_ingest_keys VALIDATE CONSTRAINT social_ingest_keys_created_by_fkey;
ALTER TABLE social_ingest_batches VALIDATE CONSTRAINT social_ingest_batches_key_id_fkey;
ALTER TABLE social_ingest_items VALIDATE CONSTRAINT social_ingest_items_batch_id_fkey;

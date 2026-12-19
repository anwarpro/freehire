-- migrate: no-transaction
-- Curriculum counts need current visibility for many IDs, but no job bodies.
-- Keep ordinary writes available while building this covering partial index.
CREATE INDEX CONCURRENTLY IF NOT EXISTS jobs_public_curriculum_visibility_idx
ON jobs(id) WHERE NOT is_private AND closed_at IS NULL AND duplicate_of IS NULL;

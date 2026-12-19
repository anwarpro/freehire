-- migrate: no-transaction
-- The live projection can be large; keep writes available during index creation.
CREATE INDEX CONCURRENTLY IF NOT EXISTS curriculum_matches_public_version_idx
ON curriculum_matches(matcher_version,mapping_version,job_id DESC);

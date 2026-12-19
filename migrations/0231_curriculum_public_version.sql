-- Apply before the app/worker release. Existing projections are not published
-- until the normal worker confirms the current matching algorithm.
-- squawk-ignore adding-not-nullable-field -- constant default is metadata-only on supported PostgreSQL
ALTER TABLE curriculum_matches ADD COLUMN IF NOT EXISTS matcher_version text NOT NULL DEFAULT '';

CREATE VIEW curriculum_public_jobs AS
SELECT m.job_id,m.effective_tracks,m.matcher_version,m.mapping_version
FROM curriculum_matches m
JOIN curriculum_config c ON c.singleton AND c.version=m.mapping_version
JOIN jobs j ON j.id=m.job_id
WHERE NOT j.is_private AND j.closed_at IS NULL AND j.duplicate_of IS NULL
AND NOT EXISTS(SELECT 1 FROM curriculum_outbox o WHERE o.job_id=m.job_id)
AND (m.reviewed_tracks IS NULL OR
 (m.reviewed_hash=m.input_hash AND m.reviewed_mapping_version=m.mapping_version));

-- Bounded matching supplies the new metadata; never rebuild inside a migration.
UPDATE curriculum_scan_state SET cursor_id=0,upper_id=0,complete=false,processed=0,last_error='' WHERE singleton;

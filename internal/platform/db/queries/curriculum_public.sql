-- name: ListPublicCurriculumCounts :many
WITH counts AS (
 SELECT track,count(*)::bigint AS jobs
 FROM curriculum_public_jobs p CROSS JOIN LATERAL unnest(p.effective_tracks) AS track
 WHERE p.matcher_version=sqlc.arg(matcher_version)::text GROUP BY track
)
SELECT COALESCE(t.value->>'id','')::text AS id,COALESCE(t.value->>'label','')::text AS label,
 COALESCE(n.jobs,0)::bigint AS jobs
FROM curriculum_config c CROSS JOIN LATERAL jsonb_array_elements(c.payload->'tracks') WITH ORDINALITY AS t(value,position)
LEFT JOIN counts n ON n.track=t.value->>'id'
WHERE c.singleton AND (t.value->>'enabled')::boolean IS TRUE
ORDER BY t.position;

-- name: GetPublicCurriculumTrack :one
SELECT COALESCE(t.value->>'id','')::text AS id,COALESCE(t.value->>'label','')::text AS label
FROM curriculum_config c CROSS JOIN LATERAL jsonb_array_elements(c.payload->'tracks') t(value)
WHERE c.singleton AND t.value->>'id'=sqlc.arg(track)::text AND (t.value->>'enabled')::boolean IS TRUE;

-- name: CountPublicCurriculumJobs :one
SELECT count(*) FROM curriculum_public_jobs p
WHERE p.matcher_version=sqlc.arg(matcher_version)::text
AND p.effective_tracks @> ARRAY[sqlc.arg(track)::text];

-- name: ListPublicCurriculumJobs :many
SELECT j.* FROM curriculum_public_jobs p JOIN jobs j ON j.id=p.job_id
WHERE p.matcher_version=sqlc.arg(matcher_version)::text
AND p.effective_tracks @> ARRAY[sqlc.arg(track)::text]
AND NOT j.is_private AND j.closed_at IS NULL AND j.duplicate_of IS NULL
ORDER BY p.job_id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: ListUnversionedCurriculumJobs :many
SELECT m.job_id FROM curriculum_matches m JOIN jobs j ON j.id=m.job_id
WHERE m.matcher_version='' AND m.mapping_version=sqlc.arg(mapping_version)
AND NOT j.is_private AND j.closed_at IS NULL AND j.duplicate_of IS NULL
ORDER BY m.job_id DESC LIMIT sqlc.arg(page_limit);

-- name: GetPublicCurriculumVersion :one
SELECT version FROM curriculum_config WHERE singleton;

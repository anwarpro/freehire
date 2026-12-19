-- name: ListPublicCurriculumCounts :many
WITH counts AS (
 SELECT track,count(*)::bigint AS jobs
 FROM curriculum_public_jobs p CROSS JOIN LATERAL unnest(p.effective_tracks) AS track
 WHERE p.matcher_version=sqlc.arg(matcher_version)::text
 -- Empty and disabled-only projections cannot contribute to a public count.
 -- Use the existing track GIN index before joining jobs or expanding labels.
 AND p.effective_tracks && ARRAY(
  SELECT t.value->>'id' FROM curriculum_config c
  CROSS JOIN LATERAL jsonb_array_elements(c.payload->'tracks') t(value)
  WHERE c.singleton AND (t.value->>'enabled')::boolean IS TRUE
 )
 GROUP BY track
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
-- Resolve eligible IDs without an ordering/limit first. Otherwise a sparse track
-- can make the planner walk the entire matches primary key backwards to fill a
-- page. Count that same snapshot before paging, then fetch only the page's bodies.
WITH eligible AS MATERIALIZED (
 SELECT p.job_id FROM curriculum_public_jobs p
 WHERE p.matcher_version=sqlc.arg(matcher_version)::text
 AND p.effective_tracks @> ARRAY[sqlc.arg(track)::text]
), page AS (
 SELECT job_id,count(*) OVER () AS total FROM eligible
 ORDER BY job_id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset)
)
SELECT sqlc.embed(j),page.total FROM page JOIN jobs j ON j.id=page.job_id
WHERE NOT j.is_private AND j.closed_at IS NULL AND j.duplicate_of IS NULL
ORDER BY page.job_id DESC;

-- name: ListUnversionedCurriculumJobs :many
SELECT m.job_id FROM curriculum_matches m JOIN jobs j ON j.id=m.job_id
WHERE m.matcher_version='' AND m.mapping_version=sqlc.arg(mapping_version)
AND NOT j.is_private AND j.closed_at IS NULL AND j.duplicate_of IS NULL
ORDER BY m.job_id DESC LIMIT sqlc.arg(page_limit);

-- name: GetPublicCurriculumVersion :one
SELECT version FROM curriculum_config WHERE singleton;

-- name: CreateCurriculumSyllabus :one
INSERT INTO curriculum_syllabuses(track_id,label,cohort,source,source_hash,analysis_version,model,chunks,created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
ON CONFLICT(track_id,cohort,source_hash,analysis_version,model) DO UPDATE SET track_id=EXCLUDED.track_id
RETURNING *;

-- name: ListCurriculumSyllabuses :many
SELECT id,track_id,label,cohort,status,error,created_at,published_version,published_at,
jsonb_array_length(chunks)::integer AS total_sections,
jsonb_array_length(results)::integer AS completed_sections
FROM curriculum_syllabuses ORDER BY id DESC LIMIT 100;

-- name: GetCurriculumSyllabus :one
SELECT * FROM curriculum_syllabuses WHERE id=$1;

-- name: CountRecentCurriculumSyllabuses :one
SELECT count(*) FROM curriculum_syllabuses WHERE created_by=$1 AND created_at > now()-interval '1 day';

-- name: ClaimCurriculumSyllabus :one
UPDATE curriculum_syllabuses SET status='processing',lease_until=now()+interval '2 minutes',attempts=attempts+1,error=''
WHERE id=$1 AND status<>'ready' AND (lease_until IS NULL OR lease_until<now())
AND attempts<40 RETURNING *;

-- name: CompleteCurriculumSection :one
UPDATE curriculum_syllabuses SET results=results || sqlc.arg(result)::jsonb,
status=CASE WHEN jsonb_array_length(results)+1=jsonb_array_length(chunks) THEN 'ready' ELSE 'queued' END,
lease_until=NULL,error=''
WHERE id=$1 AND attempts=$2 AND status='processing' RETURNING *;

-- name: FailCurriculumSection :exec
UPDATE curriculum_syllabuses SET status='failed',lease_until=NULL,error=$3
WHERE id=$1 AND attempts=$2 AND status='processing';

-- name: PublishCurriculumSyllabus :exec
UPDATE curriculum_syllabuses SET published_version=$2,published_at=now() WHERE id=$1;

-- name: FindCurriculumSyllabus :one
SELECT * FROM curriculum_syllabuses
WHERE track_id=$1 AND cohort=$2 AND source_hash=$3 AND analysis_version=$4 AND model=$5;

-- name: ListFacebookGroupSources :many
SELECT * FROM facebook_group_sources ORDER BY id;

-- name: ListEnabledFacebookGroupSources :many
SELECT * FROM facebook_group_sources WHERE enabled AND collection_method='apify' ORDER BY last_attempt_at NULLS FIRST, id LIMIT 100;

-- name: CreateFacebookGroupSource :one
INSERT INTO facebook_group_sources (name, url) VALUES ($1, $2) RETURNING *;

-- name: UpdateFacebookGroupSource :one
UPDATE facebook_group_sources SET name = $2, enabled = $3, version = version + 1
WHERE id = $1 AND version = $4 RETURNING *;

-- name: ClaimFacebookGroupSource :one
-- Claim before any paid request. Concurrent workers cannot buy duplicate runs.
UPDATE facebook_group_sources
SET last_attempt_at = now(), last_error = 'collection_pending', last_jobs = 0,
    last_posts = 0, last_unreadable = 0, last_run_id = ''
WHERE id = $1 AND enabled AND collection_method='apify'
  AND (last_attempt_at IS NULL OR last_attempt_at <= now() - (sqlc.arg(interval_hours)::integer * INTERVAL '1 hour'))
RETURNING *;

-- name: RecordFacebookGroupAttempt :exec
UPDATE facebook_group_sources SET last_error = sqlc.arg(last_error),
    last_jobs = sqlc.arg(last_jobs), last_posts = sqlc.arg(last_posts),
    last_unreadable = sqlc.arg(last_unreadable), last_run_id = sqlc.arg(last_run_id),
    last_success_at = CASE WHEN sqlc.arg(last_error) = '' THEN now() ELSE last_success_at END,
    collected_through_at = CASE WHEN sqlc.arg(complete)::boolean THEN sqlc.narg(collected_through_at)::timestamptz ELSE collected_through_at END
WHERE id = sqlc.arg(id) AND last_attempt_at = sqlc.arg(claimed_at)::timestamptz;

-- name: GetFacebookGroupPost :one
SELECT * FROM facebook_group_posts WHERE url = $1;

-- name: StoreFacebookGroupPost :exec
-- Store raw content before extraction; cached jobs remain until extraction succeeds.
INSERT INTO facebook_group_posts (url, source_id, post_id, text_content, media, posted_at, last_run_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (url) DO UPDATE SET text_content = EXCLUDED.text_content, media = EXCLUDED.media,
    posted_at = EXCLUDED.posted_at, last_run_id = EXCLUDED.last_run_id, updated_at = now();

-- name: SaveFacebookGroupExtraction :exec
UPDATE facebook_group_posts SET content_hash = $2, jobs = $3 WHERE url = $1;

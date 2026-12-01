-- name: ListLinkedInFeedSources :many
SELECT * FROM linkedin_feed_sources ORDER BY id;

-- name: ListEnabledLinkedInFeedSources :many
SELECT * FROM linkedin_feed_sources WHERE enabled ORDER BY last_attempt_at NULLS FIRST, id LIMIT 100;

-- name: CreateLinkedInFeedSource :one
INSERT INTO linkedin_feed_sources (name, url) VALUES ($1, $2) RETURNING *;

-- name: UpdateLinkedInFeedSource :one
UPDATE linkedin_feed_sources SET name = $2, enabled = $3, version = version + 1
WHERE id = $1 AND version = $4 RETURNING *;

-- name: RecordLinkedInFeedAttempt :exec
UPDATE linkedin_feed_sources SET last_attempt_at = now(), last_error = $2,
    last_jobs = $3, last_success_at = CASE WHEN $2 = '' THEN now() ELSE last_success_at END
WHERE id = $1;

-- name: GetLinkedInFeedPost :one
SELECT * FROM linkedin_feed_posts WHERE url = $1;

-- name: SaveLinkedInFeedPost :exec
INSERT INTO linkedin_feed_posts (url, content_hash, jobs) VALUES ($1, $2, $3)
ON CONFLICT (url) DO UPDATE SET content_hash = EXCLUDED.content_hash, jobs = EXCLUDED.jobs, updated_at = now();

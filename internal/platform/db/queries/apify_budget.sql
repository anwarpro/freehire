-- name: LockApifyCollectionBudget :exec
SELECT pg_advisory_xact_lock(728194021);

-- name: ReserveApifyCollection :one
INSERT INTO apify_collection_attempts (collection_key, reserved_cents)
SELECT sqlc.arg(collection_key)::text, sqlc.arg(reserved_cents)::bigint
WHERE NOT EXISTS (
    SELECT 1 FROM apify_collection_attempts
    WHERE collection_key = sqlc.arg(collection_key)
      AND created_at > now() - INTERVAL '24 hours'
)
AND (SELECT COALESCE(sum(reserved_cents), 0) FROM apify_collection_attempts
     WHERE created_at >= (date_trunc('day', now() AT TIME ZONE 'Asia/Dhaka') AT TIME ZONE 'Asia/Dhaka'))
     + sqlc.arg(reserved_cents) <= 100
AND (SELECT COALESCE(sum(reserved_cents), 0) FROM apify_collection_attempts
     WHERE created_at >= date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
     + sqlc.arg(reserved_cents) <= 1500
RETURNING id;

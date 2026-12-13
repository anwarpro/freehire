-- name: CreateSocialIngestKey :one
INSERT INTO social_ingest_keys(name, token_hash, token_prefix, source_ids, daily_limit, created_by)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING *;

-- name: ListSocialIngestKeys :many
SELECT id,name,token_prefix,source_ids,daily_limit,created_at,expires_at,revoked_at
FROM social_ingest_keys ORDER BY id DESC LIMIT 100;

-- name: AuthenticateSocialIngestKey :one
SELECT id,source_ids,daily_limit FROM social_ingest_keys
WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>now();

-- name: LockSocialIngestKey :one
SELECT id,source_ids,daily_limit FROM social_ingest_keys
WHERE id=$1 AND revoked_at IS NULL AND expires_at>now() FOR UPDATE;

-- name: RevokeSocialIngestKey :execrows
UPDATE social_ingest_keys SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL;

-- name: SocialIngestSources :many
SELECT id,name,url,enabled,collection_method FROM facebook_group_sources
WHERE id=ANY($1::bigint[]) ORDER BY id;

-- name: LockSocialIngestSources :many
SELECT id,name,url,enabled,collection_method FROM facebook_group_sources
WHERE id=ANY($1::bigint[]) ORDER BY id FOR UPDATE;

-- name: SetExternalFacebookSource :exec
UPDATE facebook_group_sources SET collection_method='external',version=version+1 WHERE id=$1;

-- name: GetSocialIngestBatchByClient :one
SELECT * FROM social_ingest_batches WHERE key_id=$1 AND client_batch_id=$2;

-- name: GetSocialIngestBatch :one
SELECT * FROM social_ingest_batches WHERE id=$1 AND key_id=$2;

-- name: SocialIngestDailyCount :one
SELECT COALESCE(sum(item_count),0)::integer FROM social_ingest_batches
WHERE key_id=$1 AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: CreateSocialIngestBatch :exec
INSERT INTO social_ingest_batches(id,key_id,client_batch_id,payload_hash,item_count) VALUES($1,$2,$3,$4,$5);

-- name: CreateSocialIngestItem :execrows
INSERT INTO social_ingest_items(id,batch_id,item_index,source_id,post_id,url,raw_text,posted_at,observed_at,content_hash,status,duplicate_of)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING;

-- name: FindSocialIngestOriginal :one
SELECT batch_id FROM social_ingest_items WHERE source_id=$1 AND post_id=$2 AND content_hash=$3 AND status <> 'duplicate';

-- name: ListSocialIngestItems :many
SELECT id,item_index,source_id,post_id,url,status,duplicate_of,jobs_saved,error,attempts
FROM social_ingest_items WHERE batch_id=$1 ORDER BY item_index;

-- name: ClaimSocialIngestItem :one
UPDATE social_ingest_items SET status='processing',attempts=attempts+1,lease_at=now()
WHERE id=(SELECT id FROM social_ingest_items
    WHERE (status='queued' OR (status='processing' AND lease_at<now()-interval '10 minutes')) AND attempts<3
    ORDER BY created_at,item_index FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING *;

-- name: SocialIngestItemAllowed :one
SELECT EXISTS(SELECT 1 FROM social_ingest_batches b JOIN social_ingest_keys k ON k.id=b.key_id
JOIN facebook_group_sources s ON s.id=$2
WHERE b.id=$1 AND k.revoked_at IS NULL AND k.expires_at>now()
AND s.id=ANY(k.source_ids) AND s.enabled AND s.collection_method='external')::boolean;

-- name: SocialIngestNewerPostExists :one
SELECT EXISTS(SELECT 1 FROM social_ingest_items WHERE source_id=$1 AND post_id=$2
AND observed_at>$3 AND status IN ('processed','needs_review'))::boolean;

-- name: FinishSocialIngestItem :exec
UPDATE social_ingest_items SET status=$2,jobs_saved=$3,error=$4 WHERE id=$1 AND status='processing';

-- name: ExpireSocialIngestLeases :exec
UPDATE social_ingest_items SET status='failed',error='Worker stopped during the final attempt; administrator review required'
WHERE status='processing' AND attempts>=3 AND lease_at<now()-interval '10 minutes';

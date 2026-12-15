-- name: EnqueueCompanyCareerDiscovery :many
INSERT INTO company_career_discoveries(candidate_id,candidate_version,requested_by,automatic)
SELECT c.id,c.version,sqlc.narg(actor_id)::bigint,sqlc.arg(automatic)::boolean
FROM company_source_candidates c
WHERE NOT EXISTS (SELECT 1 FROM company_career_discoveries old WHERE old.candidate_id=c.id) AND c.status <> 'ignored' AND c.board_id IS NULL AND c.linkedin_source_id IS NULL AND c.facebook_source_id IS NULL
AND (cardinality(sqlc.arg(candidate_ids)::bigint[])=0 OR c.id=ANY(sqlc.arg(candidate_ids)::bigint[]))
ORDER BY c.id LIMIT sqlc.arg(batch_limit)::integer
ON CONFLICT(candidate_id) DO NOTHING RETURNING candidate_id;

-- name: ClaimCompanyCareerDiscovery :one
UPDATE company_career_discoveries d SET state='running',attempts=d.attempts+1,lease_until=now()+interval '3 minutes',updated_at=now()
WHERE d.candidate_id=(SELECT candidate_id FROM company_career_discoveries WHERE (state='queued' OR (state='running' AND lease_until<now())) AND attempts<3 AND next_attempt_at<=now() ORDER BY candidate_id FOR UPDATE SKIP LOCKED LIMIT 1)
RETURNING *;

-- name: FinishCompanyCareerDiscovery :execrows
UPDATE company_career_discoveries SET state=sqlc.arg(state),reason=sqlc.arg(reason),evidence=sqlc.arg(evidence),board_id=sqlc.narg(board_id)::bigint,checked_at=now(),updated_at=now(),lease_until=NULL,next_attempt_at=CASE WHEN sqlc.arg(state)::text='queued' THEN now()+interval '30 minutes'*attempts ELSE next_attempt_at END
WHERE candidate_id=sqlc.arg(candidate_id) AND state='running' AND attempts=sqlc.arg(attempts);

-- name: ListCompanyCareerDiscoveries :many
SELECT d.*,c.display_name,CASE WHEN b.status='retired' THEN 'paused' WHEN h.consecutive_failures>0 THEN 'collection_failed' WHEN h.last_success_at IS NOT NULL THEN 'healthy' ELSE 'awaiting_first_collection' END::text AS collection_state FROM company_career_discoveries d JOIN company_source_candidates c ON c.id=d.candidate_id LEFT JOIN boards b ON b.id=d.board_id LEFT JOIN board_health h ON h.provider=b.provider AND lower(h.board)=lower(b.board) AND h.region=b.region
WHERE d.candidate_id>sqlc.arg(after_id) AND (sqlc.arg(state)::text='' OR d.state=sqlc.arg(state) OR (sqlc.arg(state)='needs_review' AND d.state='enabled' AND (h.consecutive_failures>0 OR b.status='retired')))
ORDER BY d.candidate_id LIMIT 51;

-- name: CountCompanyCareerDiscoveryStates :many
SELECT state,count(*) AS total FROM company_career_discoveries GROUP BY state ORDER BY state;

-- name: GetCompanyDiscoveryInputs :many
SELECT DISTINCT unnest(urls)::text AS url FROM company_source_input_rows WHERE candidate_id=$1 ORDER BY url LIMIT 21;

-- name: LockCompanyDiscoveryCandidate :one
SELECT * FROM company_source_candidates WHERE id=$1 FOR UPDATE;

-- name: CompanyDiscoverySlugExists :one
SELECT EXISTS(SELECT 1 FROM jobs WHERE company_slug=$1 AND NOT is_private) AS found;

-- name: ResetCompanyCareerDiscovery :execrows
UPDATE company_career_discoveries d SET state='queued',attempts=0,next_attempt_at=now(),candidate_version=c.version,lease_until=NULL,reason='',evidence='{}',requested_by=sqlc.narg(actor_id)::bigint,automatic=sqlc.arg(automatic),updated_at=now()
FROM company_source_candidates c WHERE d.candidate_id=c.id AND d.candidate_id=sqlc.arg(candidate_id) AND d.state IN ('needs_review','failed','stale') AND c.status<>'ignored' AND c.board_id IS NULL AND c.linkedin_source_id IS NULL AND c.facebook_source_id IS NULL;

-- name: ExpireCompanyCareerDiscoveryLeases :exec
UPDATE company_career_discoveries SET state='failed',reason='worker_attempts_exhausted',lease_until=NULL,updated_at=now()
WHERE state='running' AND lease_until<now() AND attempts>=3;

-- name: LockCompanyDiscoverySlug :exec
SELECT pg_advisory_xact_lock(hashtextextended('company-discovery:' || sqlc.arg(slug)::text, 0));

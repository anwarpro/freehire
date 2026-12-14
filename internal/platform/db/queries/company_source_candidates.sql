-- name: LockCompanySourceImport :exec
SELECT pg_advisory_xact_lock(225, 1);

-- name: GetCompanySourceImportByHash :one
SELECT * FROM company_source_imports WHERE content_hash = $1;

-- name: CreateCompanySourceImport :one
INSERT INTO company_source_imports (content_hash, filename, format, row_count, imported_by)
VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ListCompanySourceImports :many
SELECT * FROM company_source_imports ORDER BY id DESC LIMIT 20;

-- name: CountExistingCompanyCandidates :one
SELECT count(*) FROM company_source_candidates WHERE name_key = ANY($1::text[]);

-- name: ImportCompanySourceCandidates :exec
INSERT INTO company_source_candidates (name_key, display_name)
SELECT DISTINCT ON (item->>'key') item->>'key', item->>'name'
FROM jsonb_array_elements(sqlc.arg(payload)::jsonb) item
ORDER BY item->>'key', (item->>'row_number')::integer
ON CONFLICT (name_key) DO UPDATE SET
    version = company_source_candidates.version + 1,
    status = CASE WHEN company_source_candidates.status IN ('reviewed', 'ignored') THEN 'needs_research' ELSE company_source_candidates.status END,
    updated_at = now();

-- name: ImportCompanySourceRows :exec
INSERT INTO company_source_input_rows (import_id, candidate_id, row_number, original_name, district, raw_fields, urls, website_hosts)
SELECT sqlc.arg(import_id), c.id, (item->>'row_number')::integer, item->>'name', item->>'district', item->'raw',
    ARRAY(SELECT jsonb_array_elements_text(item->'urls')),
    ARRAY(SELECT jsonb_array_elements_text(item->'hosts'))
FROM jsonb_array_elements(sqlc.arg(payload)::jsonb) item
JOIN company_source_candidates c ON c.name_key = item->>'key';

-- name: RecordCompanySourceImportEvents :exec
INSERT INTO company_source_review_events (candidate_id, actor_id, version, snapshot)
SELECT DISTINCT c.id, sqlc.arg(actor_id)::bigint, c.version,
    jsonb_build_object('action', 'import', 'import_id', sqlc.arg(import_id)::bigint, 'status', c.status)
FROM company_source_candidates c JOIN company_source_input_rows r ON r.candidate_id=c.id
WHERE r.import_id=sqlc.arg(import_id);

-- name: ListCompanySourceCandidates :many
SELECT c.*,
    (SELECT count(*) FROM company_source_input_rows r WHERE r.candidate_id=c.id) AS input_rows,
    (SELECT count(DISTINCT host) FROM company_source_input_rows r CROSS JOIN unnest(r.website_hosts) host WHERE r.candidate_id=c.id) AS website_host_count,
    EXISTS (SELECT 1 FROM company_source_input_rows r JOIN company_source_input_rows other ON other.candidate_id <> c.id AND other.website_hosts && r.website_hosts WHERE r.candidate_id=c.id) AS shared_host
FROM company_source_candidates c
WHERE c.id > sqlc.arg(after_id)
AND (sqlc.arg(status)::text = '' OR c.status = sqlc.arg(status))
AND (sqlc.arg(search)::text = '' OR strpos(lower(c.display_name), lower(sqlc.arg(search))) > 0
    OR EXISTS (SELECT 1 FROM company_source_input_rows r WHERE r.candidate_id=c.id AND strpos(lower(r.original_name), lower(sqlc.arg(search))) > 0))
ORDER BY c.id LIMIT 51;

-- name: GetCompanySourceCandidate :one
SELECT * FROM company_source_candidates WHERE id=$1;

-- name: ListCompanySourceSharedHosts :many
SELECT DISTINCT c.id, c.display_name, c.status
FROM company_source_input_rows own
JOIN company_source_input_rows other ON other.candidate_id <> own.candidate_id AND other.website_hosts && own.website_hosts
JOIN company_source_candidates c ON c.id=other.candidate_id
WHERE own.candidate_id=$1
ORDER BY c.id LIMIT 30;

-- name: ListCompanySourceInputRows :many
SELECT r.*, i.filename, i.content_hash, i.format FROM company_source_input_rows r
JOIN company_source_imports i ON i.id=r.import_id
WHERE r.candidate_id=sqlc.arg(candidate_id) AND r.id > sqlc.arg(after_id)
ORDER BY r.id LIMIT 101;

-- name: ListCompanySourceRegistry :many
SELECT 'board'::text AS kind, id, company AS name, COALESCE(url, '')::text AS url, status::text AS state,
    provider, board, region FROM boards
UNION ALL
SELECT 'linkedin'::text, id, name, url, CASE WHEN enabled THEN 'enabled' ELSE 'paused' END, 'linkedin'::text, ''::text, ''::text FROM linkedin_feed_sources
UNION ALL
SELECT 'facebook_group'::text, id, name, url, CASE WHEN enabled THEN 'enabled' ELSE 'paused' END, 'facebook'::text, ''::text, ''::text FROM facebook_group_sources;

-- name: ReviewCompanySourceCandidate :one
UPDATE company_source_candidates SET display_name=sqlc.arg(display_name), status=sqlc.arg(status), notes=sqlc.arg(notes),
    board_id=sqlc.narg(board_id), linkedin_source_id=sqlc.narg(linkedin_source_id), facebook_source_id=sqlc.narg(facebook_source_id),
    reviewed_by=sqlc.arg(actor_id), reviewed_at=now(), version=version+1, updated_at=now()
WHERE id=sqlc.arg(id) AND version=sqlc.arg(expected_version)
RETURNING *;

-- name: CreateCompanySourceReviewEvent :exec
INSERT INTO company_source_review_events (candidate_id, actor_id, version, snapshot) VALUES ($1, $2, $3, $4);

-- name: ListCompanySourceReviewEvents :many
SELECT * FROM company_source_review_events WHERE candidate_id=$1 ORDER BY id DESC LIMIT 20;

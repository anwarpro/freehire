-- Apply before deploying company-list import and review. This registry is not a crawl roster.
CREATE TABLE company_source_imports (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    content_hash text NOT NULL UNIQUE,
    filename text NOT NULL,
    format text NOT NULL CHECK (format IN ('bangladesh', 'placements')),
    row_count bigint NOT NULL CHECK (row_count > 0),
    imported_by bigint REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX company_source_imports_actor_idx ON company_source_imports(imported_by);

CREATE TABLE company_source_candidates (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name_key text NOT NULL UNIQUE,
    display_name text NOT NULL,
    status text NOT NULL DEFAULT 'imported' CHECK (status IN ('imported', 'needs_research', 'reviewed', 'ignored')),
    notes text NOT NULL DEFAULT '',
    board_id bigint REFERENCES boards(id) ON DELETE SET NULL,
    linkedin_source_id bigint REFERENCES linkedin_feed_sources(id) ON DELETE SET NULL,
    facebook_source_id bigint REFERENCES facebook_group_sources(id) ON DELETE SET NULL,
    reviewed_by bigint REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(board_id, linkedin_source_id, facebook_source_id) <= 1)
);
CREATE INDEX company_source_candidates_reviewer_idx ON company_source_candidates(reviewed_by);
CREATE INDEX company_source_candidates_board_idx ON company_source_candidates(board_id);
CREATE INDEX company_source_candidates_linkedin_idx ON company_source_candidates(linkedin_source_id);
CREATE INDEX company_source_candidates_facebook_idx ON company_source_candidates(facebook_source_id);
CREATE INDEX company_source_candidates_status_idx ON company_source_candidates(status, id);

CREATE TABLE company_source_input_rows (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    import_id bigint NOT NULL REFERENCES company_source_imports(id),
    candidate_id bigint NOT NULL REFERENCES company_source_candidates(id),
    row_number bigint NOT NULL CHECK (row_number >= 2),
    original_name text NOT NULL,
    district text NOT NULL,
    raw_fields jsonb NOT NULL,
    urls text[] NOT NULL,
    website_hosts text[] NOT NULL,
    UNIQUE (import_id, row_number)
);
CREATE INDEX company_source_input_rows_candidate_idx ON company_source_input_rows(candidate_id, id);
CREATE INDEX company_source_input_rows_hosts_idx ON company_source_input_rows USING gin(website_hosts);

CREATE TABLE company_source_review_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    candidate_id bigint NOT NULL REFERENCES company_source_candidates(id),
    actor_id bigint REFERENCES users(id) ON DELETE SET NULL,
    version bigint NOT NULL,
    snapshot jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX company_source_review_events_candidate_idx ON company_source_review_events(candidate_id, id DESC);
CREATE INDEX company_source_review_events_actor_idx ON company_source_review_events(actor_id);

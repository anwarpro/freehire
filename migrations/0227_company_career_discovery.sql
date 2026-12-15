-- Apply before deploying bulk company discovery. Existing collection is unchanged.
CREATE TABLE company_career_discoveries (
    candidate_id bigint PRIMARY KEY REFERENCES company_source_candidates(id),
    candidate_version bigint NOT NULL,
    requested_by bigint REFERENCES users(id) ON DELETE SET NULL,
    automatic boolean NOT NULL DEFAULT false,
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','enabled','needs_review','failed','stale')),
    -- Retry attempts are constrained to0..3, never an unbounded identifier/counter.
    -- squawk-ignore prefer-bigint-over-int
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
    reason text NOT NULL DEFAULT '',
    evidence jsonb NOT NULL DEFAULT '{}',
    board_id bigint REFERENCES boards(id) ON DELETE SET NULL,
    lease_until timestamptz,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    checked_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX company_career_discoveries_actor_idx ON company_career_discoveries(requested_by);
CREATE INDEX company_career_discoveries_board_idx ON company_career_discoveries(board_id);
CREATE INDEX company_career_discoveries_queue_idx ON company_career_discoveries(state, candidate_id);

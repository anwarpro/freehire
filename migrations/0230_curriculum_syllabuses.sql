-- Apply before deploying the syllabus authoring API.
CREATE TABLE curriculum_syllabuses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    track_id text NOT NULL,
    label text NOT NULL,
    cohort text NOT NULL DEFAULT '',
    source text NOT NULL,
    source_hash text NOT NULL,
    analysis_version text NOT NULL,
    model text NOT NULL,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','processing','ready','failed')),
    chunks jsonb NOT NULL,
    results jsonb NOT NULL DEFAULT '[]',
    attempts bigint NOT NULL DEFAULT 0,
    lease_until timestamptz,
    error text NOT NULL DEFAULT '',
    created_by bigint REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_version bigint,
    published_at timestamptz,
    UNIQUE (track_id, cohort, source_hash, analysis_version, model)
);
CREATE INDEX curriculum_syllabuses_creator ON curriculum_syllabuses(created_by);
CREATE INDEX curriculum_syllabuses_track ON curriculum_syllabuses(track_id, id DESC);

-- Apply before deploying the Facebook group admin or ingestion worker.
CREATE TABLE facebook_group_sources (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    url text NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    last_attempt_at timestamptz,
    last_success_at timestamptz,
    collected_through_at timestamptz,
    last_error text NOT NULL DEFAULT '',
    last_jobs bigint NOT NULL DEFAULT 0,
    last_posts bigint NOT NULL DEFAULT 0,
    last_unreadable bigint NOT NULL DEFAULT 0,
    last_run_id text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE facebook_group_posts (
    url text PRIMARY KEY,
    source_id bigint NOT NULL REFERENCES facebook_group_sources(id),
    post_id text NOT NULL,
    text_content text NOT NULL,
    media jsonb NOT NULL DEFAULT '[]',
    posted_at timestamptz,
    content_hash text NOT NULL DEFAULT '',
    jobs jsonb NOT NULL DEFAULT '[]',
    last_run_id text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX facebook_group_posts_source_idx ON facebook_group_posts(source_id);

INSERT INTO facebook_group_sources (name, url) VALUES
('Find Web Developer Bangladesh', 'https://www.facebook.com/groups/findwebdeveloperbd/');

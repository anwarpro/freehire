-- Apply before deploying the admin source manager or updated ingest worker.
CREATE TABLE linkedin_feed_sources (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    url text NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    last_attempt_at timestamptz,
    last_success_at timestamptz,
    last_error text NOT NULL DEFAULT '',
    last_jobs bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE linkedin_feed_posts (
    url text PRIMARY KEY,
    content_hash text NOT NULL,
    jobs jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO linkedin_feed_sources (name, url) VALUES
('Talent Mesh Tech', 'https://www.linkedin.com/company/talent-mesh-tech/posts/'),
('NextIntern Bangladesh', 'https://www.linkedin.com/company/nextintern-bangladesh/posts/'),
('LinkedIn group 40257012', 'https://www.linkedin.com/groups/40257012/');

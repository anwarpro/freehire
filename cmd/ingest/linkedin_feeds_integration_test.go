//go:build integration

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

type feedPostExtractor struct{ calls int }

func (e *feedPostExtractor) Extract(_ context.Context, text string, _ telegram.Kind) (telegram.Extraction, error) {
	e.calls++
	return telegram.Extraction{Jobs: []telegram.ExtractedJob{{Title: "Python Engineer", Company: "LinkedIn Feed Integration", Location: "Dhaka, Bangladesh", Description: text}}}, nil
}
func TestLinkedInFeedJobsUseSharedStorageAndCache(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	q := db.New(pool)
	page := &linkedinStoreFixture{body: `<article data-id="urn:li:activity:910000003"><div class="main-feed-activity-card__commentary">Hiring Python developers. Build Django APIs and PostgreSQL services.</div></article>`}
	extractor := &feedPostExtractor{}
	adapter := &linkedInFeedAdapter{url: "https://www.linkedin.com/company/test/", collector: linkedinfeed.Collector{HTTP: page, Extractor: extractor, Cache: q}}
	runner := pipeline.Runner{Registry: map[string]sources.Source{"linkedin": adapter}, Store: newDBStore(pool, 1, nil, nil, defaultSeenPolicy())}
	crawl := func(wantFailure bool) {
		t.Helper()
		stats, err := runner.Run(ctx, []sources.CompanyEntry{{Provider: "linkedin"}})
		if err != nil || (stats.Total().Failed > 0) != wantFailure {
			t.Fatalf("%+v %v", stats, err)
		}
	}
	crawl(false)
	crawl(false)
	var before db.Job
	if err := pool.QueryRow(ctx, `SELECT id, public_slug, url, description FROM jobs WHERE source='linkedin'`).Scan(&before.ID, &before.PublicSlug, &before.URL, &before.Description); err != nil {
		t.Fatal(err)
	}
	if extractor.calls != 1 || before.URL != "https://www.linkedin.com/feed/update/urn:li:activity:910000003/" {
		t.Fatal(extractor.calls, before.URL)
	}
	page.body = strings.ReplaceAll(page.body, "PostgreSQL services.", "PostgreSQL services and machine learning pipelines.")
	crawl(false)
	var after db.Job
	if err := pool.QueryRow(ctx, `SELECT id, public_slug, description FROM jobs WHERE source='linkedin'`).Scan(&after.ID, &after.PublicSlug, &after.Description); err != nil {
		t.Fatal(err)
	}
	if extractor.calls != 2 || after.ID != before.ID || after.PublicSlug != before.PublicSlug || !strings.Contains(after.Description, "machine learning") {
		t.Fatal("post update lost identity or content")
	}
	page.body = "<h1>Sign in</h1>"
	crawl(true)
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE source='linkedin' AND closed_at IS NULL`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("failure changed jobs: count=%d err=%v", count, err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM search_outbox WHERE job_id=$1`, before.ID).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("search outbox count=%d: %v", queued, err)
	}
}

func TestLinkedInFeedPaidAttemptIsReservedAcrossWorkers(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	q := db.New(pool)
	feeds, err := q.ListEnabledLinkedInFeedSources(ctx)
	if err != nil || len(feeds) == 0 {
		t.Fatal(err)
	}
	input := db.ClaimLinkedInFeedSourceParams{ID: feeds[0].ID, IntervalHours: 6}
	if _, err = q.ClaimLinkedInFeedSource(ctx, input); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimLinkedInFeedSource(ctx, input); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("duplicate paid attempt allowed: %v", err)
	}
	stored, err := q.ListLinkedInFeedSources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stored[0].LastError != "collection_pending" {
		t.Fatal("crash would look like a completed run")
	}
	if _, err = pool.Exec(ctx, `UPDATE linkedin_feed_sources SET enabled=false,last_attempt_at=now()-interval '7 hours' WHERE id=$1`, input.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimLinkedInFeedSource(ctx, input); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("paused source claimed: %v", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE linkedin_feed_sources SET enabled=true WHERE id=$1`, input.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimLinkedInFeedSource(ctx, input); err != nil {
		t.Fatal(err)
	}
}

//go:build integration

package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ai/enrich"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

type facebookVacancyExtractor struct{}

func (facebookVacancyExtractor) Extract(context.Context, string, telegram.Kind) (telegram.Extraction, error) {
	return telegram.Extraction{Jobs: []telegram.ExtractedJob{{Title: "Frontend Developer", Company: "Test Software", Location: "Dhaka, Bangladesh", Description: "নিয়োগ চলছে\nReact.js and TypeScript\nApply: https://example.test/apply"}}}, nil
}

func TestFacebookCanonicalIngestionAndRepeatImport(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	q := db.New(pool)
	groups, err := q.ListFacebookGroupSources(ctx)
	if err != nil || len(groups) != 1 {
		t.Fatal(groups, err)
	}
	posted := time.Now().Add(-time.Hour)
	result := facebookfeed.Result{RunID: "pilot1", Posts: []facebookfeed.Post{{ID: "3044177932581980", URL: groups[0].URL + "posts/3044177932581980/", Text: "Hiring React engineers in Dhaka", PostedAt: &posted, Media: json.RawMessage(`[]`)}}}
	collector := facebookfeed.Collector{Store: q, Extractor: facebookVacancyExtractor{}}
	store := newDBStore(pool, enrich.Version, newCrawledSet(), newWriteTally(), seenPolicy{})
	for range 2 {
		jobs, e := collector.Extract(ctx, groups[0].ID, result)
		if e != nil {
			t.Fatal(e)
		}
		adapter := &facebookGroupAdapter{jobs: jobs}
		runner := pipeline.Runner{Registry: map[string]sources.Source{"facebook": adapter}, Store: store}
		stats, e := runner.Run(ctx, []sources.CompanyEntry{{Provider: "facebook"}})
		if e != nil || stats.Total().Ingested != 1 || stats.Total().Failed != 0 {
			t.Fatalf("%+v %v", stats.Total(), e)
		}
	}
	var count int
	var description, url string
	if err = pool.QueryRow(ctx, `SELECT count(*),min(description),min(url) FROM jobs WHERE source='facebook' AND NOT is_private`).Scan(&count, &description, &url); err != nil || count != 1 || url != result.Posts[0].URL {
		t.Fatalf("count=%d url=%s %v", count, url, err)
	}
	var searchCount, enrichmentCount int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM search_outbox`).Scan(&searchCount); err != nil || searchCount < 1 {
		t.Fatal("search not queued", err)
	}
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM enrichment_outbox`).Scan(&enrichmentCount); err != nil || enrichmentCount < 1 {
		t.Fatal("enrichment not queued", err)
	}
}

package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
)

type linkedInSearchAdapter struct {
	jobs       []sources.Job
	fetchError error
}

func (*linkedInSearchAdapter) Provider() string { return "linkedin" }
func (a *linkedInSearchAdapter) Fetch(context.Context, sources.CompanyEntry) ([]sources.Job, error) {
	return a.jobs, a.fetchError
}

func collectLinkedInSearch(ctx context.Context, pool *pgxpool.Pool, store pipeline.Store) int {
	cfg, err := linkedinfeed.LoadConfig()
	if err != nil {
		log.Printf("linkedin search config: %v", err)
		return 1
	}
	if !cfg.Configured || cfg.Provider != "apify" {
		return 0
	}
	if err = reserveApifyCollection(ctx, pool, "linkedin-job-search", linkedinfeed.SearchChargeUSD); err != nil {
		log.Printf("linkedin search: %v", err)
		if !errors.Is(err, errApifyCollectionPaused) {
			return 1
		}
		return 0
	}
	now := time.Now()
	log.Printf("linkedin search: locations=%v, Bangladesh recent/all-age role slices, searches=%d, maximum %d jobs, cap=$%.2f", linkedinfeed.SearchLocations(now), len(linkedinfeed.SearchURLs(now)), linkedinfeed.SearchMaxJobs, linkedinfeed.SearchChargeUSD)
	jobs, err := linkedinfeed.NewApify(cfg).SearchJobs(ctx, now)
	// Let the normal runner record both paid-search failures and successes in
	// the existing LinkedIn board health rather than leaving guest-search health stale.
	runner := pipeline.Runner{Registry: map[string]sources.Source{"linkedin": &linkedInSearchAdapter{jobs: jobs, fetchError: err}}, Store: store, BoardHealth: newBoardHealth(pool)}
	stats, err := runner.Run(ctx, []sources.CompanyEntry{{Provider: "linkedin"}})
	total := stats.Total()
	log.Printf("linkedin search: fetched=%d ingested=%d failed=%d unreadable=%d", len(jobs), total.Ingested, total.Failed, total.Unreadable)
	if err != nil || total.Failed+total.Interrupted > 0 {
		return 1
	}
	return 0
}

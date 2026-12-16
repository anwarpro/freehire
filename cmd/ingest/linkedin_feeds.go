package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
)

type linkedInFeedAdapter struct {
	collector  linkedinfeed.Collector
	url        string
	fetchError error
}

func (*linkedInFeedAdapter) Provider() string { return "linkedin" }
func (a *linkedInFeedAdapter) Fetch(ctx context.Context, _ sources.CompanyEntry) ([]sources.Job, error) {
	jobs, err := a.collector.Fetch(ctx, a.url)
	a.fetchError = err
	return jobs, err
}
func collectLinkedInFeeds(ctx context.Context, pool *pgxpool.Pool, store pipeline.Store) int {
	q := db.New(pool)
	feeds, err := q.ListEnabledLinkedInFeedSources(ctx)
	if err != nil {
		log.Printf("linkedin feeds: %v", err)
		return 1
	}
	if len(feeds) == 0 {
		return 0
	}
	feedConfig, configErr := linkedinfeed.LoadConfig()
	var extractor telegram.Extractor
	cfg := config.LoadLLM()
	if cfg.Require() == nil {
		client, flush, e := llm.NewClient(cfg.Settings(cfg.Model), "linkedin-posts")
		if e != nil {
			log.Printf("linkedin feed extractor: %v", e)
		} else {
			defer flush()
			extractor = telegram.NewLangChainExtractor(client)
		}
	}
	collector := linkedinfeed.Collector{HTTP: sources.NewClient(), Extractor: extractor, Cache: q}
	if configErr == nil && feedConfig.Provider == "apify" {
		collector.Posts = linkedinfeed.NewApify(feedConfig)
	}
	failed := 0
	for _, feed := range feeds {
		if configErr == nil && !feedConfig.Due(feed.LastAttemptAt.Time, time.Now()) {
			continue
		}
		if ctx.Err() != nil {
			return failed + 1
		}
		// Bound each source so one blocked feed cannot consume the entire crawl.
		sourceTimeout := 90 * time.Second
		if feedConfig.Provider == "apify" {
			sourceTimeout = 180 * time.Second
		}
		feedCtx, cancel := context.WithTimeout(ctx, sourceTimeout)
		adapter := &linkedInFeedAdapter{collector: collector, url: feed.URL}
		runner := pipeline.Runner{Registry: map[string]sources.Source{"linkedin": adapter}, Store: store}
		var stats pipeline.RunStats
		var runErr error
		if configErr != nil {
			runErr = configErr
		} else if !feedConfig.Configured {
			runErr = fmt.Errorf("%s", feedConfig.Message)
		} else if extractor == nil {
			runErr = fmt.Errorf("configure LLM_BASE_URL, LLM_API_KEY and LLM_MODEL before LinkedIn post collection")
		} else {
			_, claimErr := q.ClaimLinkedInFeedSource(feedCtx, db.ClaimLinkedInFeedSourceParams{ID: feed.ID, IntervalHours: int32(feedConfig.IntervalHours)})
			if errors.Is(claimErr, pgx.ErrNoRows) {
				cancel()
				continue
			}
			if claimErr != nil {
				runErr = claimErr
			} else {
				if feedConfig.Provider == "apify" {
					runErr = reserveApifyCollection(feedCtx, pool, fmt.Sprintf("linkedin-feed-%d", feed.ID), feedConfig.MaxChargeUSD)
				}
				if runErr == nil {
					stats, runErr = runner.Run(feedCtx, []sources.CompanyEntry{{Provider: "linkedin"}})
				}
			}
		}
		cancel()
		total := stats.Total()
		message := ""
		if adapter.fetchError != nil {
			message = adapter.fetchError.Error()
		} else if runErr != nil {
			message = runErr.Error()
		} else if total.Failed > 0 || total.Interrupted > 0 {
			message = fmt.Sprintf("collection incomplete: %d failed, %d interrupted", total.Failed, total.Interrupted)
		}
		if message != "" {
			failed++
		}
		recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = q.RecordLinkedInFeedAttempt(recordCtx, db.RecordLinkedInFeedAttemptParams{ID: feed.ID, LastError: message, LastJobs: int64(total.Ingested)})
		recordCancel()
		if err != nil {
			log.Printf("linkedin feed status: %v", err)
			failed++
		}
		log.Printf("linkedin feed %s: ingested=%d error=%q", feed.URL, total.Ingested, message)
	}
	return failed
}

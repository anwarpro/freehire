package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
)

type facebookGroupAdapter struct{ jobs []sources.Job }

func (*facebookGroupAdapter) Provider() string { return "facebook" }
func (a *facebookGroupAdapter) Fetch(context.Context, sources.CompanyEntry) ([]sources.Job, error) {
	return a.jobs, nil
}

// collectFacebookGroups uses the canonical store but never runs the complete-board
// stale sweep: a Facebook feed is only a moving slice of a group's posts.
func collectFacebookGroups(ctx context.Context, pool *pgxpool.Pool, store pipeline.Store) int {
	q := db.New(pool)
	groups, err := q.ListEnabledFacebookGroupSources(ctx)
	if err != nil {
		log.Printf("facebook groups: %v", err)
		return 1
	}
	if len(groups) == 0 {
		return 0
	}
	cfg, configErr := facebookfeed.LoadConfig()
	var extractor telegram.Extractor
	lcfg := config.LoadLLM()
	if lcfg.Require() == nil {
		client, flush, e := llm.NewClient(lcfg.Settings(lcfg.Model), "facebook-posts")
		if e == nil {
			defer flush()
			extractor = telegram.NewSocialPostExtractor(client)
		}
	}
	collector := facebookfeed.Collector{Store: q, Extractor: extractor}
	remote := facebookfeed.NewApify(cfg)
	failed := 0
	for _, group := range groups {
		if ctx.Err() != nil {
			return failed + 1
		}
		// Reserve the source before validation or paid work; failures cannot spin on each cron tick.
		claimed, e := q.ClaimFacebookGroupSource(ctx, db.ClaimFacebookGroupSourceParams{ID: group.ID, IntervalHours: int32(cfg.IntervalHours)})
		if errors.Is(e, pgx.ErrNoRows) {
			continue
		}
		if e != nil {
			log.Printf("facebook claim: %v", e)
			failed++
			continue
		}
		attemptCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
		var result facebookfeed.Result
		var stats pipeline.RunStats
		var attemptErr error
		switch {
		case configErr != nil:
			attemptErr = configErr
		case !cfg.Configured:
			attemptErr = fmt.Errorf("%s", cfg.Message)
		case extractor == nil:
			attemptErr = fmt.Errorf("configure LLM_BASE_URL, LLM_API_KEY and LLM_MODEL before Facebook collection")
		default:
			attemptErr = reserveApifyCollection(attemptCtx, pool, fmt.Sprintf("facebook-group-%d", group.ID), cfg.MaxChargeUSD)
			if attemptErr == nil {
				result, attemptErr = remote.FetchPosts(attemptCtx, group.URL, facebookfeed.Since(group.CollectedThroughAt.Time, time.Now()))
			}
			if attemptErr == nil {
				jobs, extractErr := collector.Extract(attemptCtx, group.ID, result)
				adapter := &facebookGroupAdapter{jobs: jobs}
				runner := pipeline.Runner{Registry: map[string]sources.Source{"facebook": adapter}, Store: store}
				stats, attemptErr = runner.Run(attemptCtx, []sources.CompanyEntry{{Provider: "facebook"}})
				if attemptErr == nil {
					attemptErr = extractErr
				}
			}
		}
		cancel()
		total := stats.Total()
		complete := attemptErr == nil && total.Failed == 0 && total.Interrupted == 0 && total.Skipped == 0 && result.Complete
		message := ""
		switch {
		case attemptErr != nil:
			message = attemptErr.Error()
		case total.Failed+total.Interrupted+total.Skipped > 0:
			message = "some extracted jobs could not be saved; collection will retry"
		case !result.Complete:
			message = "post or spending limit reached; collected posts were saved, but coverage is incomplete. Increase the Facebook collection limit to catch up."
		}
		if result.Unreadable > 0 {
			if message != "" {
				message += "; "
			}
			message += fmt.Sprintf("%d posts had no readable text; review the original posts for image-only adverts", result.Unreadable)
		}
		if message != "" {
			failed++
		}
		recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		e = q.RecordFacebookGroupAttempt(recordCtx, db.RecordFacebookGroupAttemptParams{ID: group.ID, ClaimedAt: claimed.LastAttemptAt, LastError: message, LastJobs: int64(total.Ingested), LastPosts: int64(len(result.Posts)), LastUnreadable: int64(result.Unreadable), LastRunID: result.RunID, Complete: complete, CollectedThroughAt: pgtype.Timestamptz{Time: result.Through, Valid: !result.Through.IsZero()}})
		recordCancel()
		if e != nil {
			log.Printf("facebook status: %v", e)
			failed++
		}
		log.Printf("facebook group %d: posts=%d saved=%d unreadable=%d run=%s error=%q", group.ID, len(result.Posts), total.Ingested, result.Unreadable, result.RunID, message)
	}
	return failed
}

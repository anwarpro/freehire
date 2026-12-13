package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
)

// One bounded worker shares the existing Facebook extractor and canonical store.
// It never calls Apify and never performs a stale-board close sweep.
func collectFacebookIntake(ctx context.Context, pool *pgxpool.Pool, store pipeline.Store) int {
	cfg := config.LoadLLM()
	if cfg.Require() != nil {
		log.Print("social intake: extraction model is not configured; queued posts retained")
		return 1
	}
	client, flush, err := llm.NewClient(cfg.Settings(cfg.Model), "facebook-posts")
	if err != nil {
		return 1
	}
	defer flush()
	return processFacebookIntake(ctx, pool, store, telegram.NewSocialPostExtractor(client))
}

func processFacebookIntake(ctx context.Context, pool *pgxpool.Pool, store pipeline.Store, extractor telegram.Extractor) int {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 1
	}
	defer conn.Release()
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(734052222)").Scan(&locked); err != nil {
		return 1
	}
	if !locked {
		return 0
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(cleanup, "SELECT pg_advisory_unlock(734052222)")
	}()
	q := db.New(pool)
	if err = q.ExpireSocialIngestLeases(ctx); err != nil {
		return 1
	}
	collector := facebookfeed.Collector{Store: q, Extractor: extractor}
	for n := 0; n < 10 && ctx.Err() == nil; n++ {
		item, err := q.ClaimSocialIngestItem(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0
		}
		if err != nil {
			return 1
		}
		status, message, saved := "processed", "", 0
		allowed, e := q.SocialIngestItemAllowed(ctx, db.SocialIngestItemAllowedParams{ID: item.BatchID, ID_2: item.SourceID})
		if e != nil {
			return 1
		}
		newer, e := q.SocialIngestNewerPostExists(ctx, db.SocialIngestNewerPostExistsParams{SourceID: item.SourceID, PostID: item.PostID, ObservedAt: item.ObservedAt})
		if e != nil {
			return 1
		}
		prior, priorErr := q.GetFacebookGroupPost(ctx, item.URL)
		if priorErr != nil && !errors.Is(priorErr, pgx.ErrNoRows) {
			return 1
		}
		switch {
		case !allowed:
			status, message = "rejected", "Source disabled or intake key revoked/expired"
		case newer:
			status, message = "rejected", "A newer observation of this post was already processed"
		case strings.TrimSpace(item.RawText) == "":
			status, message = "needs_review", "No readable text supplied; review the original image or post"
		case priorErr == nil && prior.ContentHash != "" && (prior.TextContent != item.RawText || prior.PostedAt.Valid != item.PostedAt.Valid || (prior.PostedAt.Valid && !prior.PostedAt.Time.Equal(item.PostedAt.Time))):
			status, message = "needs_review", "Known post content or publication time changed; review existing roles before applying the update"
		default:
			attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
			post := facebookfeed.Post{ID: item.PostID, URL: item.URL, Text: item.RawText}
			if item.PostedAt.Valid {
				post.PostedAt = &item.PostedAt.Time
			}
			jobs, extractErr := collector.Extract(attempt, item.SourceID, facebookfeed.Result{RunID: "intake-" + item.BatchID, Posts: []facebookfeed.Post{post}})
			if extractErr == nil {
				stillAllowed, checkErr := q.SocialIngestItemAllowed(attempt, db.SocialIngestItemAllowedParams{ID: item.BatchID, ID_2: item.SourceID})
				if checkErr != nil {
					extractErr = checkErr
				} else if !stillAllowed {
					status, message = "rejected", "Source or key was disabled during extraction"
				}
				if extractErr == nil && stillAllowed {
					adapter := &facebookGroupAdapter{jobs: jobs}
					runner := pipeline.Runner{Registry: map[string]sources.Source{"facebook": adapter}, Store: store}
					stats, runErr := runner.Run(attempt, []sources.CompanyEntry{{Provider: "facebook"}})
					total := stats.Total()
					saved = total.Ingested
					if runErr != nil || total.Failed+total.Interrupted+total.Skipped > 0 {
						extractErr = errors.New("save failed")
					}
				}
			}
			cancel()
			if extractErr != nil {
				status, message = "queued", "Processing failed; automatically retrying"
				if item.Attempts >= 3 {
					status, message = "failed", "Processing failed after three attempts; administrator review required"
				}
				log.Printf("social intake item %s: %v", item.ID, extractErr)
			}
		}
		record, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = q.FinishSocialIngestItem(record, db.FinishSocialIngestItemParams{ID: item.ID, Status: status, JobsSaved: int64(saved), Error: message})
		cancel()
		if err != nil {
			return 1
		}
		log.Printf("social intake item=%s status=%s jobs_saved=%d", item.ID, status, saved)
		if status == "queued" {
			return 1
		}
	}
	return 0
}

package main

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/platform/db"
)

var errApifyCollectionPaused = errors.New("Apify collection paused")

// Reserve the full run cap, never refund it on errors or ambiguous starts.
// All automatic LinkedIn/Facebook paid collections share $0.50/day and $15/month.
// The remaining $4 of the requested $19 covers platform fees; an account-level
// $19 usage limit must also be set in Apify to bound unrelated usage and overhead.
func reserveApifyCollection(ctx context.Context, pool *pgxpool.Pool, key string, charge float64) error {
	if math.IsNaN(charge) || math.IsInf(charge, 0) || charge < 0.01 || charge > 0.50 {
		return fmt.Errorf("Apify run cap must be within $0.01–$0.50 for the shared budget")
	}
	cfg, err := linkedinfeed.LoadConfig()
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := db.New(tx)
	if err = q.LockApifyCollectionBudget(ctx); err != nil {
		return err
	}
	used, limit, err := linkedinfeed.NewApify(cfg).MonthlyUsage(ctx)
	if err != nil {
		return err
	}
	if used+charge > math.Min(limit, 15) {
		return fmt.Errorf("%w: account spending threshold reached", errApifyCollectionPaused)
	}
	_, err = q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: key, ReservedCents: int64(math.Ceil(charge * 100))})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: daily/monthly budget or 24-hour collection limit reached", errApifyCollectionPaused)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

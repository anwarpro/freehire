//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestApifyReservationsSerializeDailyCapAndSurviveRetries(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			defer tx.Rollback(ctx)
			q := db.New(tx)
			if err = q.LockApifyCollectionBudget(ctx); err != nil {
				t.Error(err)
				return
			}
			_, err = q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: fmt.Sprintf("source-%d", i), ReservedCents: 10})
			if errors.Is(err, pgx.ErrNoRows) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			if err = tx.Commit(ctx); err != nil {
				t.Error(err)
				return
			}
			admitted.Add(1)
		}(i)
	}
	wg.Wait()
	if admitted.Load() != 10 {
		t.Fatal("daily cap did not hold", admitted.Load())
	}
	// Make room today, but retain a recent reservation for the same source.
	if _, err := pool.Exec(ctx, `DELETE FROM apify_collection_attempts WHERE id NOT IN (SELECT min(id) FROM apify_collection_attempts)`); err != nil {
		t.Fatal(err)
	}
	var key string
	if err := pool.QueryRow(ctx, `SELECT collection_key FROM apify_collection_attempts`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	q := db.New(pool)
	if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: key, ReservedCents: 10}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("retry bought a duplicate paid attempt", err)
	}
	// Previous days still count toward the monthly ceiling.
	if _, err := pool.Exec(ctx, `INSERT INTO apify_collection_attempts(collection_key,reserved_cents,created_at) SELECT 'past-'||g,50,date_trunc('month',now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' FROM generate_series(1,30) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: "month-overflow", ReservedCents: 10}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("monthly cap did not hold", err)
	}
}

func TestExpandedLinkedInRunSharesTheOneDollarBudget(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	q := db.New(pool)
	// Eight existing ten-cent source/feed attempts leave exactly twenty cents.
	for i := 0; i < 8; i++ {
		if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: fmt.Sprintf("other-%d", i), ReservedCents: 10}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: "linkedin-job-search", ReservedCents: int64(linkedinfeed.SearchChargeUSD * 100)}); err != nil {
		t.Fatal("expanded run did not fit the remaining budget", err)
	}
	if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: "overflow", ReservedCents: 1}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("one-dollar cap overflowed", err)
	}
	// Even with daily room restored, an expanded run cannot buy a second same-day attempt.
	if _, err := pool.Exec(ctx, `DELETE FROM apify_collection_attempts WHERE collection_key <> 'linkedin-job-search'`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.ReserveApifyCollection(ctx, db.ReserveApifyCollectionParams{CollectionKey: "linkedin-job-search", ReservedCents: 20}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("24-hour guard bypassed", err)
	}
}

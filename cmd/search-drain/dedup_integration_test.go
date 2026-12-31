//go:build integration

package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
	"github.com/strelov1/freehire/internal/search/search"
	"github.com/strelov1/freehire/internal/search/searchdrain"
)

func TestIncrementalIndexCollapsesRepostsAndPreservesOriginalLinks(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	q := db.New(pool)
	url, key := startMeili(t)
	client := search.NewClient(url, key)
	if err := client.EnsureIndex(ctx); err != nil {
		t.Fatal(err)
	}
	first := seedJob(t, pool, "original", "Junior Oracle Developer", "ati", "first", []string{"Dhaka"}, nil)
	copyID := seedJob(t, pool, "copy", "Junior Oracle Developer", "ati", "copy", []string{"Chittagong"}, nil)
	mid := seedJob(t, pool, "mid", "Mid-Level Oracle Developer", "ati", "mid", []string{"Dhaka"}, nil)
	body := "Develop Oracle applications with stored procedures and SQL queries. Apply to career@example.org."
	for _, id := range []int64{first, copyID, mid} {
		if _, err := pool.Exec(ctx, `UPDATE jobs SET description=$2,url='https://example.org/apply/'||id WHERE id=$1`, id, body); err != nil {
			t.Fatal(err)
		}
		enqueue(t, pool, id)
	}
	// Simulate a copy already published by the previous worker version. Its
	// suppression must produce a removal, as well as prevent future pushes.
	if err := client.IndexJobs(ctx, []search.JobDocument{{ID: copyID}}); err != nil {
		t.Fatal(err)
	}
	runner := searchdrain.Runner{Store: newDBStore(pool), Indexer: searchIndexer{client: client, q: q}}
	if _, err := runner.Run(ctx, searchdrain.RunOptions{BatchSize: 10, LeaseSeconds: 60, MaxAttempts: 3, CallTimeout: 30 * time.Second}); err != nil {
		t.Fatal(err)
	}
	var canon int64
	if err := pool.QueryRow(ctx, `SELECT duplicate_of FROM jobs WHERE id=$1`, copyID).Scan(&canon); err != nil || canon != first {
		t.Fatalf("duplicate owner=%d err=%v", canon, err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE id=ANY($1) AND url='https://example.org/apply/'||id`, []int64{first, copyID, mid}).Scan(&count); err != nil || count != 3 {
		t.Fatalf("source links retained=%d err=%v", count, err)
	}
	// The copies are filtered BEFORE this wave's push, not after a future rebuild.
	for _, id := range []int64{first, mid} {
		if found, _ := meiliDoc(t, url, key, id); !found {
			t.Fatalf("canonical %d missing", id)
		}
	}
	// The normal removal cycle cleans up copies published before this fix.
	deletions := searchdrain.DeletionRunner{Store: newDeletionStore(pool), Deleter: facetDeleter{client: client, q: db.New(pool)}}
	if _, err := deletions.Run(ctx, searchdrain.RunOptions{BatchSize: 10, LeaseSeconds: 60, MaxAttempts: 3}); err != nil {
		t.Fatal(err)
	}
	if found, _ := meiliDoc(t, url, key, copyID); found {
		t.Fatal("previously indexed copy not removed")
	}
	// Only a later copy is queued: changing group membership must also queue
	// the pre-existing owner, keeping geographic filters complete.
	later := seedJob(t, pool, "later", "Junior Oracle Developer", "ati", "later", []string{"Rajshahi"}, nil)
	if _, err := pool.Exec(ctx, `UPDATE jobs SET description=$2 WHERE id=$1`, later, body); err != nil {
		t.Fatal(err)
	}
	enqueue(t, pool, later)
	if _, err := runner.Run(ctx, searchdrain.RunOptions{BatchSize: 10, LeaseSeconds: 60, MaxAttempts: 3}); err != nil {
		t.Fatal(err)
	}
	found, cities := meiliDoc(t, url, key, first)
	if !found || !slices.Contains(cities, "Rajshahi") || !slices.Contains(cities, "Chittagong") {
		t.Fatalf("owner geography not refreshed: %v", cities)
	}
}

// A soft-closed owner cannot be found by the indexing claim, and its copies are
// deliberately unclaimable. The removal wave must promote one without a rebuild
// or a direct test-only call to the reconciler.
func TestIncrementalRemovalPromotesSurvivingCopy(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	q := db.New(pool)
	url, key := startMeili(t)
	client := search.NewClient(url, key)
	if err := client.EnsureIndex(ctx); err != nil {
		t.Fatal(err)
	}
	first := seedJob(t, pool, "owner", "Oracle Developer", "ati", "one", []string{"Dhaka"}, nil)
	copyID := seedJob(t, pool, "survivor", "Oracle Developer", "ati", "two", []string{"Dhaka"}, nil)
	body := "Develop Oracle applications and optimise database performance."
	for _, id := range []int64{first, copyID} {
		if _, err := pool.Exec(ctx, `UPDATE jobs SET description=$2 WHERE id=$1`, id, body); err != nil {
			t.Fatal(err)
		}
		enqueue(t, pool, id)
	}
	runner := searchdrain.Runner{Store: newDBStore(pool), Indexer: searchIndexer{client: client, q: q}}
	opt := searchdrain.RunOptions{BatchSize: 20, LeaseSeconds: 60, MaxAttempts: 3, CallTimeout: 30 * time.Second}
	if _, err := runner.Run(ctx, opt); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CloseJobByID(ctx, first); err != nil {
		t.Fatal(err)
	}
	deletions := searchdrain.DeletionRunner{Store: newDeletionStore(pool), Deleter: facetDeleter{client: client, q: q}}
	if _, err := deletions.Run(ctx, opt); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(ctx, opt); err != nil {
		t.Fatal(err)
	}
	if found, _ := meiliDoc(t, url, key, copyID); !found {
		t.Fatal("active survivor never promoted by ordinary cycle")
	}
	if found, _ := meiliDoc(t, url, key, first); found {
		t.Fatal("closed owner still indexed")
	}
}

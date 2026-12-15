//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestGeneralManagedExclusionCannotCloseUnscheduledCompanyJobs(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	q := db.New(pool)
	crawled := newCrawledSet()
	store := newDBStore(pool, 1, crawled, nil, defaultSeenPolicy())
	ids := map[string]int64{}
	for _, external := range []string{"general:gone", "managed:still-live"} {
		if err := store.Save(ctx, sweepTestPosting("greenhouse", external, "Platform Engineer")); err != nil {
			t.Fatal(err)
		}
		row, err := q.GetJobBySourceExternalID(ctx, db.GetJobBySourceExternalIDParams{Source: "greenhouse", ExternalID: external})
		if err != nil {
			t.Fatal(err)
		}
		ids[external] = row.ID
		ageJobForSweepTest(t, pool, row.ID, 96*time.Hour)
	}
	all := []sources.CompanyEntry{{Provider: "greenhouse", Board: "general", Company: "Acme"}, {Provider: "greenhouse", Board: "managed", Company: "Acme", Surface: "company-career"}}
	kept, excluded := excludeManagedCareerBoards(all)
	if len(kept) != 1 || !excluded {
		t.Fatal("fixture exclusion failed")
	}
	stats := pipeline.RunStats{"greenhouse": {Ingested: 1, QualifyingBoards: []string{"general"}}}
	if failed := sweep(ctx, q, sources.All(sources.NewClient()), stats, crawled, pipeline.AmbiguousBoardNames(all), excluded); failed != 0 {
		t.Fatal("sweep failed", failed)
	}
	for key, id := range ids {
		var closed *time.Time
		if err := pool.QueryRow(ctx, `SELECT closed_at FROM jobs WHERE id=$1`, id).Scan(&closed); err != nil {
			t.Fatal(err)
		}
		if (closed != nil) != (key == "general:gone") {
			t.Fatalf("unsafe lifecycle for %s: %v", key, closed)
		}
	}
}

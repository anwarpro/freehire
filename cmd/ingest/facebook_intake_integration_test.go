//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ai/enrich"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

type intakeTestExtractor struct{ calls int }

func (e *intakeTestExtractor) Extract(_ context.Context, text string, _ telegram.Kind) (telegram.Extraction, error) {
	e.calls++
	if text == "fail extraction" {
		return telegram.Extraction{}, errors.New("temporary provider failure")
	}
	if text == "not hiring" {
		return telegram.Extraction{}, nil
	}
	return telegram.Extraction{Jobs: []telegram.ExtractedJob{
		{Title: "Frontend Developer", Company: "Test Software", Description: "Hiring React developers in Dhaka"},
		{Title: "Backend Developer", Company: "Test Software", Description: "Hiring Go developers in Dhaka"},
	}}, nil
}

func TestSocialIntakeWorkerPersistsRolesAndReview(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	q := db.New(pool)
	var key int64
	if _, err := pool.Exec(ctx, `WITH u AS (INSERT INTO users(email) VALUES('intake@test.invalid') RETURNING id)
INSERT INTO social_ingest_keys(name,token_hash,token_prefix,source_ids,created_by) SELECT 'test','testhash','testprefix',ARRAY[1]::bigint[],id FROM u`); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM social_ingest_keys LIMIT 1`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if err := q.SetExternalFacebookSource(ctx, 1); err != nil {
		t.Fatal(err)
	}
	intake := facebookfeed.Intake{Pool: pool, Queries: q}
	submit := func(id int, text, batch string) facebookfeed.IntakeReceipt {
		t.Helper()
		r, err := intake.Submit(ctx, key, facebookfeed.IntakeBatch{SchemaVersion: 1, ClientBatchID: batch, Posts: []facebookfeed.IntakePost{{SourceID: 1, PostID: fmt.Sprint(id), URL: fmt.Sprintf("https://www.facebook.com/groups/findwebdeveloperbd/posts/%d/", id), RawText: text, ObservedAt: time.Now(), Visibility: "public"}}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := submit(123, "Hiring frontend and backend developers", "multi")
	submit(124, "not hiring", "negative")
	unreadable := submit(125, "", "image")
	e := &intakeTestExtractor{}
	store := newDBStore(pool, enrich.Version, newCrawledSet(), newWriteTally(), seenPolicy{})
	if code := processFacebookIntake(ctx, pool, store, e); code != 0 {
		t.Fatalf("worker exit %d", code)
	}
	got, err := intake.Receipt(ctx, key, r.ID)
	if err != nil || got.Items[0].JobsSaved != 2 || got.Items[0].Status != "processed" {
		t.Fatalf("receipt %+v %v", got, err)
	}
	got, err = intake.Receipt(ctx, key, unreadable.ID)
	if err != nil || got.Items[0].Status != "needs_review" {
		t.Fatal(got, err)
	}
	if e.calls != 2 {
		t.Fatalf("extractor calls %d", e.calls)
	}
	submit(123, "Hiring frontend and backend developers", "duplicate")
	edited := submit(123, "Changed hiring roles", "edit")
	if code := processFacebookIntake(ctx, pool, store, e); code != 0 {
		t.Fatal(code)
	}
	got, err = intake.Receipt(ctx, key, edited.ID)
	if err != nil || got.Items[0].Status != "needs_review" || e.calls != 2 {
		t.Fatal(got, err, e.calls)
	}
	var jobs int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE source='facebook'`).Scan(&jobs); err != nil || jobs != 2 {
		t.Fatal(jobs, err)
	}
	failing := submit(127, "fail extraction", "retry-bound")
	for range 3 {
		_ = processFacebookIntake(ctx, pool, store, e)
	}
	got, err = intake.Receipt(ctx, key, failing.ID)
	if err != nil || got.Items[0].Status != "failed" || got.Items[0].Attempts != 3 {
		t.Fatal(got, err)
	}
	calls := e.calls
	blocked := submit(126, "Hiring", "revoked")
	if _, err = q.RevokeSocialIngestKey(ctx, key); err != nil {
		t.Fatal(err)
	}
	if code := processFacebookIntake(ctx, pool, store, e); code != 0 {
		t.Fatal(code)
	}
	got, err = intake.Receipt(ctx, key, blocked.ID)
	if err != nil || got.Items[0].Status != "rejected" || e.calls != calls {
		t.Fatal(got, err, e.calls)
	}
	if _, err = pool.Exec(ctx, `UPDATE social_ingest_items SET status='processing',attempts=3,lease_at=now()-interval '11 minutes' WHERE batch_id=$1`, blocked.ID); err != nil {
		t.Fatal(err)
	}
	if code := processFacebookIntake(ctx, pool, store, e); code != 0 {
		t.Fatal(code)
	}
	got, err = intake.Receipt(ctx, key, blocked.ID)
	if err != nil || got.Items[0].Status != "failed" {
		t.Fatal(got, err)
	}
}

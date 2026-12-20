//go:build integration

package db

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestIndeedRevalidationIsBoundedFairAndPublic(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	now := time.Now()
	seed := func(id int, source, external string, private, closed bool, seen time.Time) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO jobs(source,external_id,url,title,public_slug,company,last_seen_at,is_private,closed_at)
   VALUES($1,$2,'https://www.indeed.com/viewjob?jk='||substring($2 from 2),'Engineer',$3,'Employer',$4,$5,CASE WHEN $6::bool THEN now() ELSE NULL END)`, source, external, fmt.Sprintf("indeed-refresh-%d", id), seen, private, closed)
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 25; i++ {
		seed(i, "indeed", fmt.Sprintf(":%016x", i), false, false, now.Add(time.Duration(i-100)*time.Hour))
	}
	seed(100, "indeed", ":eeeeeeeeeeeeeeee", true, false, now.Add(-200*time.Hour))
	seed(101, "indeed", ":dddddddddddddddd", false, true, now.Add(-200*time.Hour))
	seed(102, "other", ":cccccccccccccccc", false, false, now.Add(-200*time.Hour))
	seed(103, "indeed", "url:legacy", false, false, now.Add(-200*time.Hour))
	rows, err := New(pool).SelectIndeedRevalidationCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 20 {
		t.Fatalf("unbounded batch: %d", len(rows))
	}
	for i, row := range rows {
		if row.ExternalID != fmt.Sprintf(":%016x", i) {
			t.Fatalf("private/closed/non-native job leaked or oldest-first order lost: %v", rows)
		}
	}
}

//go:build integration

package main

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

// Exercise the production caller: omitting the verified-provider argument silently
// disables suppression, while a social source must never become an ATS canonical.
func TestSuppressionPassesVerifiedFirstPartyProviders(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	insert := func(source, externalID, company string) int64 {
		t.Helper()
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO jobs(source,external_id,url,title,description,public_slug,company,company_slug,company_slug_folded) VALUES($1,$2,'https://example.test/'||$2,'Backend Engineer','Build APIs',$2,$3,lower($3),lower($3)) RETURNING id`, source, externalID, company).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ats := insert("greenhouse", "verified-ats", "Acme")
	agg := insert("himalayas", "verified-aggregator", "Acme")
	insert("facebook", "social-source", "SocialCo")
	socialAgg := insert("himalayas", "social-aggregator", "SocialCo")
	if _, err := suppressAggregatorDuplicates(ctx, db.New(pool)); err != nil {
		t.Fatal(err)
	}
	var suppressed bool
	if err := pool.QueryRow(ctx, `SELECT duplicate_of_aggregator=$2 FROM jobs WHERE id=$1`, agg, ats).Scan(&suppressed); err != nil || !suppressed {
		t.Fatalf("verified ATS was not used: %v %v", suppressed, err)
	}
	if err := pool.QueryRow(ctx, `SELECT duplicate_of_aggregator IS NOT NULL FROM jobs WHERE id=$1`, socialAgg).Scan(&suppressed); err != nil || suppressed {
		t.Fatalf("social source used as ATS: %v %v", suppressed, err)
	}
}

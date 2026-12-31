//go:build integration

package jobdedup

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestATIReconciliationPersistsTwoRolesAndReleasesClosedOwner(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	q := db.New(pool)
	raw, err := os.ReadFile("testdata/ati.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID                              int64
		Source, Title, Description, URL string
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := pool.Exec(ctx, `INSERT INTO jobs(id,source,external_id,url,public_slug,title,company,company_slug,description) OVERRIDING SYSTEM VALUE VALUES($1::bigint,$2,($1::bigint)::text,$3,'ati-'||($1::bigint)::text,$4,'ATI Limited','ati',$5)`, r.ID, r.Source, r.URL, r.Title, r.Description); err != nil {
			t.Fatal(err)
		}
	}
	// An older private JD must never become the public vacancy's owner.
	if _, err := pool.Exec(ctx, `INSERT INTO jobs(id,source,external_id,url,public_slug,title,company_slug,description,is_private) OVERRIDING SYSTEM VALUE VALUES(1,'private','private','https://example.org','private','Junior Oracle Application Developer','ati',$1,true)`, rows[0].Description); err != nil {
		t.Fatal(err)
	}
	changed, err := ReconcileCompany(ctx, q, "ati")
	if err != nil || changed != 8 {
		t.Fatalf("changed=%d err=%v", changed, err)
	}
	var survivors, removals int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE company_slug='ati' AND NOT is_private AND duplicate_of IS NULL`).Scan(&survivors); err != nil || survivors != 2 {
		t.Fatalf("survivors=%d err=%v", survivors, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM search_delete_outbox`).Scan(&removals); err != nil || removals != 8 {
		t.Fatalf("removals=%d err=%v", removals, err)
	}
	for _, r := range rows {
		var url, body string
		if err := pool.QueryRow(ctx, `SELECT url,description FROM jobs WHERE id=$1`, r.ID).Scan(&url, &body); err != nil || url != r.URL || body != r.Description {
			t.Fatalf("source %d changed or lost: %v", r.ID, err)
		}
	}
	if n, err := ReconcileCompany(ctx, q, "ati"); err != nil || n != 0 {
		t.Fatalf("repeat changed=%d err=%v", n, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE jobs SET closed_at=now() WHERE id=1272255`); err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileCompany(ctx, q, "ati"); err != nil {
		t.Fatal(err)
	}
	var duplicate bool
	if err := pool.QueryRow(ctx, `SELECT duplicate_of IS NOT NULL FROM jobs WHERE id=1289977`).Scan(&duplicate); err != nil || duplicate {
		t.Fatalf("replacement owner not released: duplicate=%v err=%v", duplicate, err)
	}
	var requeued bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM search_outbox WHERE job_id=1289977)`).Scan(&requeued); err != nil || !requeued {
		t.Fatalf("replacement owner not queued: %v %v", requeued, err)
	}
}

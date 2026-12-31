//go:build integration

package sources

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
	"github.com/strelov1/freehire/internal/search/search"
)

func TestDataEdgeExperienceSurvivesPostgres(t *testing.T) {
	ctx := context.Background()
	q := db.New(testdb.Pool(t))
	candidate := dataEdgeCandidate(t)
	params := candidate.Fields().UpsertParams()
	if _, err := q.UpsertJob(ctx, params); err != nil {
		t.Fatal(err)
	}
	row, err := q.GetJobBySourceExternalID(ctx, db.GetJobBySourceExternalIDParams{Source: params.Source, ExternalID: params.ExternalID})
	if err != nil {
		t.Fatal(err)
	}
	if !row.ExperienceYearsMin.Valid || row.ExperienceYearsMin.Int32 != 2 {
		t.Fatalf("stored experience=%v", row.ExperienceYearsMin)
	}
	view, err := jobview.FromRow(row)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := search.FromJob(row, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]*int{"detail maximum": view.Enrichment.ExperienceYearsMax, "search maximum": doc.Enrichment.ExperienceYearsMax} {
		if e == nil || *e != 4 {
			t.Fatalf("%s=%v, want 4", name, e)
		}
	}
	t.Log("Data Edge PostgreSQL minimum=2; detail/search range=2–4; age remains 20–32 in source description")
}

package sources

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/job/job"
	"github.com/strelov1/freehire/internal/job/jobderive"
	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/search/search"
)

func dataEdgeCandidate(t *testing.T) job.Job {
	t.Helper()
	raw, err := os.ReadFile("testdata/bdjobs/data-edge-1566051.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Status string           `json:"statuscode"`
		Data   []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	d := snapshot.Data[0]
	if d["Age"] != "20 to 32 years" || !strings.Contains(d["experience"].(string), "2 to 4 years") {
		t.Fatal("native acceptance evidence changed")
	}
	// Only move the deadline into the fixture suite's existing future horizon;
	// source experience, age and job description stay byte-identical.
	d["DeadlineDB"] = "2035-11-06"
	raw, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	id := "1566051"
	page := strings.ReplaceAll(bdjobsTestPage(1, 1, 1, 1), `"Jobid":"1"`, `"Jobid":"1566051"`)
	f := &bdjobsFixture{pages: map[string]string{"1": page}, details: map[string]string{id: string(raw)}}
	rows, err := NewBDJobs(f).Fetch(context.Background(), CompanyEntry{})
	if err != nil || len(rows) != 1 {
		t.Fatalf("fetch %d: %v", len(rows), err)
	}
	row := rows[0]
	if row.ExperienceYearsMin == nil || *row.ExperienceYearsMin != 2 {
		t.Fatalf("minimum=%v, want native 2", row.ExperienceYearsMin)
	}
	if !strings.Contains(row.Description, "2 to 4 years") || !strings.Contains(row.Description, "Age 20 to 32 years") {
		t.Fatal("experience or age source information lost")
	}
	domain, err := job.New(job.Draft{Input: jobderive.Input{Source: "bdjobs", ExternalID: ":" + row.ExternalID, Title: row.Title, Company: row.Company, Location: row.Location, Description: row.Description, ExperienceYearsMin: row.ExperienceYearsMin}, URL: row.URL})
	if err != nil {
		t.Fatal(err)
	}
	return domain
}

func TestBDJobsDataEdgeAgeDoesNotBecomeExperience(t *testing.T) {
	domain := dataEdgeCandidate(t)
	params := domain.Fields().UpsertParams()
	if !params.ExperienceYearsMin.Valid || params.ExperienceYearsMin.Int32 != 2 {
		t.Fatalf("persisted minimum=%v", params.ExperienceYearsMin)
	}
	view, err := jobview.FromDomain(domain, job.Extras{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Enrichment.ExperienceYearsMin == nil || *view.Enrichment.ExperienceYearsMin != 2 || view.Enrichment.ExperienceYearsMax == nil || *view.Enrichment.ExperienceYearsMax != 4 {
		t.Fatalf("public range=%v–%v", view.Enrichment.ExperienceYearsMin, view.Enrichment.ExperienceYearsMax)
	}
	// The search document uses this same wire projection rather than raw LLM facts.
	doc, err := search.FromJob(db.Job{ID: 1, Source: "bdjobs", ExternalID: params.ExternalID, PublicSlug: params.PublicSlug, Title: params.Title, Company: params.Company, Description: params.Description, ExperienceYearsMin: params.ExperienceYearsMin}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Enrichment.ExperienceYearsMax == nil || *doc.Enrichment.ExperienceYearsMax != 4 {
		t.Fatal("search document lost native experience ceiling")
	}
	wire, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip struct {
		Enrichment struct {
			Min *int `json:"experience_years_min"`
			Max *int `json:"experience_years_max"`
		} `json:"enrichment"`
	}
	if err := json.Unmarshal(wire, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Enrichment.Min == nil || *roundTrip.Enrichment.Min != 2 || roundTrip.Enrichment.Max == nil || *roundTrip.Enrichment.Max != 4 {
		t.Fatal("public search wire is not 2–4 years")
	}
	t.Logf("Data Edge native age: %s; persisted experience: %d; API/search experience: 2–4 years", "20 to 32 years", params.ExperienceYearsMin.Int32)
}

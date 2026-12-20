//go:build integration

package search

import (
	"context"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestIntegration_DeveloperSortGlobalPaginationAndUpdates(t *testing.T) {
	ctx := context.Background()
	c := startMeili(t)
	if err := c.EnsureIndex(ctx); err != nil {
		t.Fatal(err)
	}
	stamp := pgtype.Timestamptz{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Valid: true}
	// Deliberately insert other roles and newer senior vacancies first. No job
	// has a curriculum projection or badge. Equal dates test the stable ID tie.
	jobs := []db.Job{
		{ID: 1, Title: "Junior Sales Executive", Category: "sales", Seniority: "junior"},
		{ID: 2, Title: "Senior Frontend Developer", Category: "frontend", Seniority: "senior"},
		{ID: 3, Title: "Data Analyst", Category: "data_analytics", Skills: []string{"python"}, Seniority: "intern"},
		{ID: 4, Title: "Backend Developer", Category: "backend"},
		{ID: 5, Title: "Intern MERN Developer", Category: "software_engineering", Seniority: "intern"},
		{ID: 6, Title: "Mid Next.js Developer", Category: "software_engineering", Seniority: "middle"},
		{ID: 7, Title: "Junior Python Developer", Category: "software_engineering", Seniority: "junior"},
		{ID: 8, Title: "Junior React Native Developer", Category: "mobile", Skills: []string{"react"}, Seniority: "junior"},
		{ID: 9, Title: "Lead Node.js Developer", Category: "software_engineering", Seniority: "lead"},
	}
	for id := int64(10); id <= 34; id++ {
		jobs = append(jobs, db.Job{ID: id, Title: "Junior TypeScript Developer", Category: "software_engineering", Seniority: "junior"})
	}
	jobs = append(jobs,
		db.Job{ID: 35, Title: "Associate Software Engineer (Implementation & Support)", Category: "software_engineering", Skills: []string{"python", "react"}, Seniority: "junior"},
		db.Job{ID: 36, Title: "Software Engineer II", Category: "software_engineering", Skills: []string{"react"}, Seniority: "middle"},
		db.Job{ID: 37, Title: "Software Engineer", Category: "backend", Skills: []string{"nextjs"}, Seniority: "senior"},
		db.Job{ID: 38, Title: "Software Engineer", Category: "frontend", Skills: []string{"react"}, Seniority: "intern"},
	)
	for i := range jobs {
		jobs[i].Description = "Build products. Developer role."
		jobs[i].Company = "Example"
		jobs[i].Countries = []string{"bd"}
		jobs[i].PostedAt, jobs[i].CreatedAt = stamp, stamp
	}
	// A newer junior must beat tied older juniors, but never an intern.
	jobs[6].PostedAt.Time = stamp.Time.Add(time.Hour)
	jobs[1].PostedAt.Time = stamp.Time.Add(2 * time.Hour)
	docs := make([]JobDocument, 0, len(jobs))
	for _, j := range jobs {
		doc, err := FromJob(j, nil)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, doc)
	}
	if err := c.IndexJobs(ctx, docs); err != nil {
		t.Fatal(err)
	}
	want := []int64{5, 7}
	for id := int64(10); id <= 34; id++ {
		want = append(want, id)
	}
	want = append(want, 6, 2, 9, 4, 3, 38, 1, 8, 35, 36, 37)
	var got []int64
	for offset := 0; offset < len(want); offset += 12 {
		res, err := c.Search(ctx, SearchParams{Sort: DeveloperSort(), Limit: 12, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != int64(len(want)) {
			t.Fatalf("total %d, want %d", res.Total, len(want))
		}
		for _, hit := range res.Hits {
			got = append(got, hit.ID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("paged IDs = %v, want %v", got, want)
	}
	// The exact-match sales title must not outrank a developer matching fewer
	// words. This catches the engine's default words-before-sort precedence.
	res, err := c.Search(ctx, SearchParams{Query: "developer sales", Sort: DeveloperSort(), Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) == 0 || res.Hits[0].ID != 5 {
		t.Fatalf("query priority = %+v", res.Hits)
	}
	res, err = c.Search(ctx, SearchParams{Filter: `enrichment.seniority = "junior" AND countries = "bd"`, Sort: DeveloperSort(), Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, hit := range res.Hits {
		if hit.Enrichment.Seniority != "junior" {
			t.Fatalf("wrong experience: %+v", hit)
		}
	}
	if len(res.Hits) != 29 || res.Hits[0].ID != 7 || res.Hits[28].ID != 35 {
		t.Fatalf("junior filtered order = %+v", res.Hits)
	}
	// Reindexing an edited title/category must remove previous role priority.
	changed := jobs[4]
	changed.Title, changed.Seniority = "Software Engineer", "senior"
	changed.Category, changed.Skills = "frontend", []string{"react", "python"}
	doc, err := FromJob(changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.IndexJobs(ctx, []JobDocument{doc}); err != nil {
		t.Fatal(err)
	}
	res, err = c.Search(ctx, SearchParams{Sort: DeveloperSort(), Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) != 1 || res.Hits[0].ID != 7 {
		t.Fatalf("stale priority after update: %+v", res.Hits)
	}
}

func TestIntegration_DeveloperRolesFilterThenGlobalDateOrder(t *testing.T) {
	ctx := context.Background()
	c := startMeili(t)
	if err := c.EnsureIndex(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		id           int64
		title, level string
		days         int
		skills       []string
	}{
		{1, "Senior Frontend Developer", "senior", 5, nil},
		{2, "Junior Python Developer", "junior", 180, nil},
		{3, "Node.js Developer", "middle", 2, nil},
		{4, "MERN Stack Developer", "junior", 3, nil},
		{5, "TypeScript Engineer", "senior", 4, nil},
		{6, "Backend Developer", "senior", 1, nil},
		{7, "Next.js Developer", "middle", 6, nil},
		{8, "Python Support Engineer", "junior", 0, []string{"python"}},
		{9, "Software Engineer II", "middle", 0, []string{"react", "python"}},
		{10, "React Native Developer", "junior", 0, []string{"react"}},
		{11, "Sales Executive", "junior", 0, nil},
	}
	docs := make([]JobDocument, 0, len(cases))
	for _, tc := range cases {
		stamp := pgtype.Timestamptz{Time: now.AddDate(0, 0, -tc.days), Valid: true}
		doc, err := FromJob(db.Job{ID: tc.id, Title: tc.title, Category: "software_engineering", Skills: tc.skills, Seniority: tc.level, Countries: []string{"bd"}, Description: "Complete job description.", PostedAt: stamp, CreatedAt: stamp}, nil)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, doc)
	}
	if err := c.IndexJobs(ctx, docs); err != nil {
		t.Fatal(err)
	}
	filter := FilterFromValues(url.Values{DeveloperRolesOnlyParam: {"true"}, "countries": {"bd"}})
	var ids []int64
	for offset := 0; offset < 7; offset += 2 {
		page, err := c.Search(ctx, SearchParams{Filter: filter, Sort: []string{"posted_at:desc"}, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 7 {
			t.Fatalf("filtered total=%d want7", page.Total)
		}
		for _, hit := range page.Hits {
			ids = append(ids, hit.ID)
		}
	}
	if want := []int64{6, 3, 4, 5, 1, 7, 2}; !slices.Equal(ids, want) {
		t.Fatalf("global date order=%v want%v", ids, want)
	}
}

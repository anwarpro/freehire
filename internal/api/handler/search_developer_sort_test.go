package handler

import (
	"slices"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestSearchDeveloperSortKeepsQueryFiltersAndPagination(t *testing.T) {
	for _, endpoint := range []string{"/jobs/search", "/agent/jobs/search"} {
		t.Run(endpoint, func(t *testing.T) {
			fake := &fakeSearcher{}
			app := searchApp(fake)
			if endpoint == "/agent/jobs/search" {
				app = agentSearchApp(fake, &fakeDescriptions{})
			}
			status, _ := doGet(t, app, endpoint+"?q=react&seniority=junior&countries=bd&sort=developer&limit=12&offset=12&order=desc")
			if status != fiber.StatusOK {
				t.Fatalf("status = %d", status)
			}
			want := []string{"developer_priority:asc", "seniority_rank:asc", "posted_at:desc", "id:asc"}
			if !slices.Equal(fake.got.Sort, want) {
				t.Fatalf("sort = %v", fake.got.Sort)
			}
			if fake.got.Query != "react" || fake.got.Filter == nil || fake.got.Limit != 12 || fake.got.Offset != 12 {
				t.Fatalf("lost search scope or page: %+v", fake.got)
			}
		})
	}
}

func TestSearchExplicitRelevance(t *testing.T) {
	fake := &fakeSearcher{}
	if status, _ := doGet(t, searchApp(fake), "/jobs/search?q=react&sort=relevance"); status != fiber.StatusOK {
		t.Fatalf("status %d", status)
	}
	if fake.got.Sort != nil {
		t.Fatalf("relevance unexpectedly sorted: %v", fake.got.Sort)
	}
}

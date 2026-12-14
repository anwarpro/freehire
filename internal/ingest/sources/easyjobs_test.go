package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type easyJobsFixture map[string]string

func (f easyJobsFixture) GetJSON(_ context.Context, url string, out any) error {
	raw, ok := f[url]
	if !ok {
		return fmt.Errorf("missing public response")
	}
	return json.Unmarshal([]byte(raw), out)
}

const easyHome = `https://example.easy.jobs/api/career/home`

func easyDetail(id int, slug string) string {
	return fmt.Sprintf(`{"status":"SUCCESS","data":{"state":"published","company":{"id":9,"name":"Employer"},"post":{"id":%d,"slug":%q,"title":"Go Engineer","requirements":"<p>Build APIs</p><script>bad()</script>","responsibilies":"<p>Maintain services</p>","expire_at":"2035-12-31","job_type":"on-site"},"address":{"state":{"name":"Dhaka"},"country":{"name":"Bangladesh","sort_name":"BD"}}}}`, id, slug)
}
func easyListing(jobs string) string {
	return `{"status":"SUCCESS","data":{"company":{"id":9,"name":"Actual Employer","address":{"country":{"name":"Bangladesh","sort_name":"BD"}}},"jobs":` + jobs + `}}`
}
func TestEasyJobsPublicFeedAndFacts(t *testing.T) {
	f := easyJobsFixture{easyHome: easyListing(`[{"id":1,"title":"Go Engineer","slug":"go-engineer"}]`), "https://example.easy.jobs/api/career/job/go-engineer": easyDetail(1, "go-engineer")}
	jobs, err := NewEasyJobs(f).Fetch(context.Background(), CompanyEntry{Company: "Board label", Board: "example"})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.ExternalID != "1" || j.URL != "https://example.easy.jobs/go-engineer" || j.Company != "Actual Employer" || j.Location != "Dhaka, Bangladesh" || len(j.Countries) != 1 || j.Countries[0] != "bd" || j.WorkMode != "onsite" || j.ApplicationDeadline == nil || j.ApplicationDeadline.UTC().Format("2006-01-02T15:04:05Z") != "2035-12-31T18:00:00Z" || j.Removed || strings.Contains(j.Description, "script") || !strings.Contains(j.Description, "Maintain services") {
		t.Fatalf("lost source facts: %+v", j)
	}
	f["https://example.easy.jobs/api/career/job/go-engineer"] = strings.Replace(easyDetail(1, "go-engineer"), "2035-12-31", "2020-12-31", 1)
	jobs, err = NewEasyJobs(f).Fetch(context.Background(), CompanyEntry{Company: "Employer", Board: "example"})
	if err != nil || !jobs[0].Removed {
		t.Fatalf("expired job published: %+v %v", jobs, err)
	}
}
func TestEasyJobsPaginationMustProveCompleteness(t *testing.T) {
	f := easyJobsFixture{easyHome: easyListing(`{"data":[{"id":1,"title":"Engineer","slug":"one"}],"current_page":1,"last_page":2,"total":2}`), easyHome + "?page=2": easyListing(`{"data":[{"id":2,"title":"Engineer","slug":"two"}],"current_page":2,"last_page":2,"total":2}`), "https://example.easy.jobs/api/career/job/one": easyDetail(1, "one"), "https://example.easy.jobs/api/career/job/two": easyDetail(2, "two")}
	e := CompanyEntry{Company: "Employer", Board: "example"}
	jobs, err := NewEasyJobs(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("pagination: %+v %v", jobs, err)
	}
	for _, raw := range []string{easyListing(`{"data":[],"current_page":2,"last_page":2,"total":2}`), easyListing(`{"data":[{"id":1,"title":"Engineer","slug":"one"}],"current_page":2,"last_page":2,"total":2}`), easyListing(`{"data":[],"current_page":2,"last_page":3,"total":2}`), `{"status":"ERROR"}`} {
		f[easyHome+"?page=2"] = raw
		if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted truncated/changed pager: %s", raw)
		}
	}
	delete(f, easyHome+"?page=2")
	if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("ignored later-page request failure")
	}
}
func TestEasyJobsEmptyChangedAndUnreadable(t *testing.T) {
	e := CompanyEntry{Company: "Employer", Board: "example"}
	f := easyJobsFixture{easyHome: easyListing(`[]`)}
	if jobs, err := NewEasyJobs(f).Fetch(context.Background(), e); err != nil || len(jobs) != 0 {
		t.Fatalf("valid empty feed: %v", err)
	}
	for _, raw := range []string{`{}`, `{"status":"SUCCESS","data":{"jobs":[]}}`, easyListing(`null`), easyListing(`{"data":[],"current_page":1,"last_page":1}`), easyListing(`[{"id":1,"title":"Engineer","slug":"../admin"}]`), easyListing(`[{"id":1,"title":"Engineer","slug":"one"},{"id":1,"title":"Engineer","slug":"one"}]`)} {
		f[easyHome] = raw
		if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted unverified feed: %s", raw)
		}
	}
	f[easyHome] = easyListing(`[{"id":1,"title":"Engineer","slug":"one"}]`)
	if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("ignored unreadable detail")
	}
	for _, raw := range []string{easyDetail(2, "one"), strings.Replace(easyDetail(1, "one"), `"id":9`, `"id":10`, 1), strings.Replace(easyDetail(1, "one"), `"state":"published"`, `"state":"draft"`, 1), strings.Replace(easyDetail(1, "one"), "2035-12-31", "unknown", 1)} {
		f["https://example.easy.jobs/api/career/job/one"] = raw
		if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted unverified detail: %s", raw)
		}
	}
	for _, board := range []string{"app", "www", "content", "analytics", "https://elsewhere.test", "a/b", "x.example"} {
		e.Board = board
		if _, err := NewEasyJobs(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted invalid board %q", board)
		}
	}
}

func TestEasyJobsBangladeshEmployerCalendar(t *testing.T) {
	var employer easyJobsAddress
	if err := json.Unmarshal([]byte(`{"country":{"sort_name":"BD","name":"Bangladesh"}}`), &employer); err != nil {
		t.Fatal(err)
	}
	at := easyJobsDeadline("2035-12-15", employer)
	if at == nil || at.UTC().Format("2006-01-02T15:04:05Z") != "2035-12-15T18:00:00Z" {
		t.Fatalf("employer deadline day drifted: %v", at)
	}
	explicit := easyJobsDeadline("2035-12-15T22:00:00Z", employer)
	if explicit == nil || explicit.UTC().Format("2006-01-02T15:04:05Z") != "2035-12-15T22:00:00Z" {
		t.Fatal("explicit source offset was changed")
	}
}

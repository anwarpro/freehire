package linkedinfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSearchJobsPartitionsRecentAndOlderRolesWithinPaidCap(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	starts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sensitive-token" {
			t.Error("missing header authentication")
		}
		switch r.URL.Path {
		case "/acts/" + searchActor + "/runs":
			starts++
			q := r.URL.Query()
			if q.Get("maxTotalChargeUsd") != "0.20" || q.Get("maxItems") != "120" || q.Get("timeout") != "180" || q.Get("restartOnError") != "false" {
				t.Error("unbounded paid search", q)
			}
			var input struct {
				URLs []struct {
					URL string `json:"url"`
				} `json:"startUrls"`
				Rows    int  `json:"maxRowsPerUrl"`
				Company bool `json:"companyProfile"`
				Enrich  bool `json:"enrichCompany"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			actualURLs := make([]string, 0, len(input.URLs))
			for _, entry := range input.URLs {
				actualURLs = append(actualURLs, entry.URL)
			}
			if !slices.Equal(actualURLs, SearchURLs(now)) || input.Rows != 10 || input.Company || input.Enrich {
				t.Errorf("wrong partitioned input: %+v", input)
			}
			if len(input.URLs)*input.Rows > SearchMaxJobs {
				t.Fatal("searches can overrun the paid item cap")
			}
			fmt.Fprint(w, `{"data":{"id":"search1","status":"SUCCEEDED","defaultDatasetId":"jobs1"}}`)
		case "/datasets/jobs1/items":
			if r.URL.Query().Get("limit") != "121" {
				t.Error("missing oversized-output sentinel")
			}
			fmt.Fprint(w, `[{"id":"12345","jobUrl":"https://www.linkedin.com/jobs/view/12345/","title":"Full Stack Developer","companyName":"Example","description":"Build APIs","location":"Dhaka, Bangladesh","publishedAt":"2025-01-01T00:00:00Z"}]`)
		default:
			t.Error("unexpected request", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = server.URL
	jobs, err := a.SearchJobs(context.Background(), now)
	if err != nil || len(jobs) != 1 || jobs[0].ExternalID != "12345" || jobs[0].PostedAt == nil || jobs[0].PostedAt.Year() != 2025 || starts != 1 {
		t.Fatalf("old still-listed job lost: %+v %v starts=%d", jobs, err, starts)
	}
}

func TestSearchURLsGiveEveryBangladeshRoleRecentAndAllAgeDiscovery(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	urls := SearchURLs(now)
	if len(urls) != 12 {
		t.Fatal(urls)
	}
	seen := map[string]int{}
	families := map[string]int{}
	for i, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "www.linkedin.com" || u.Path != "/jobs/search/" {
			t.Fatalf("unsafe search URL %q", raw)
		}
		q := u.Query()
		location := q.Get("location")
		seen[location]++
		if i < 10 {
			if location != "Bangladesh" {
				t.Fatal("foreign market crowded Bangladesh slice")
			}
			keywords := q.Get("keywords")
			families[keywords]++
			if i%2 == 0 {
				if q.Get("f_TPR") != "r604800" || q.Get("sortBy") != "DD" {
					t.Fatal("recent slice lost newest order")
				}
			} else {
				if q.Has("f_TPR") || q.Get("sortBy") != "R" {
					t.Fatal("older still-active jobs are age-filtered or ordered behind newest jobs")
				}
			}
		}
	}
	if len(families) != 5 || seen["Bangladesh"] != 10 {
		t.Fatalf("missing role/country allocation: %v %v", families, seen)
	}
	text := strings.Join(urls, " ")
	decoded, _ := url.QueryUnescape(text)
	for _, role := range []string{"fullstack", "frontend", "backend", "junior", "intern"} {
		if !strings.Contains(decoded, role) {
			t.Errorf("missing %s", role)
		}
	}
	for _, n := range families {
		if n != 2 {
			t.Fatal("role does not have both age slices")
		}
	}
	locations := SearchLocations(now)
	if seen[locations[1]] != 1 || seen[locations[2]] != 1 {
		t.Fatal("regional rotation lost")
	}
}

func TestSearchRowsKeepBangladeshFirstAndRetainForeignJobs(t *testing.T) {
	row := searchRow{ID: "12345", URL: "https://www.linkedin.com/jobs/view/12345/", Title: "Engineer", Company: "Example", Location: "Singapore", Published: "2026-12-15", Description: "Build <script>bad()</script>\nAPIs"}
	bd := row
	bd.ID = "12346"
	bd.URL = "https://www.linkedin.com/jobs/view/12346/"
	bd.Location = "Dhaka, Bangladesh"
	foreign := row
	foreign.ID = "12347"
	foreign.URL = "https://www.linkedin.com/jobs/view/12347/"
	foreign.Location = "London, United Kingdom"
	closed := bd
	closed.ID = "12348"
	closed.URL = "https://www.linkedin.com/jobs/view/12348/"
	closed.State = "CLOSED"
	jobs, err := parseSearchRows([]searchRow{row, foreign, bd, row, closed})
	if err != nil || len(jobs) != 3 || jobs[0].ExternalID != "12346" || jobs[1].Location != "Singapore" || jobs[2].Location != "London, United Kingdom" || jobs[0].PostedAt == nil || jobs[0].PostedAt.Format("2006-01-02") != "2026-12-15" || strings.Contains(jobs[0].Description, "<script>") {
		t.Fatalf("%+v %v", jobs, err)
	}
	row.ID = "999"
	if _, err = parseSearchRows([]searchRow{row}); err == nil {
		t.Fatal("accepted wrong job identity")
	}
	if _, err = parseSearchRows(make([]searchRow, SearchMaxJobs+1)); err == nil {
		t.Fatal("accepted oversized batch")
	}
}

func TestSearchRotationAlwaysIncludesBangladesh(t *testing.T) {
	seen := map[string]bool{}
	for day := 0; day < 30; day++ {
		locations := SearchLocations(time.Date(2026, 12, 1+day, 0, 0, 0, 0, time.UTC))
		if len(locations) != 3 || locations[0] != "Bangladesh" || locations[1] == "Bangladesh" {
			t.Fatal(locations)
		}
		seen[locations[1]] = true
	}
	if len(seen) != len(asianMarkets) {
		t.Fatal("rotation omitted markets", seen)
	}
}

func TestMonthlyUsageReadsAccountTotals(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/users/me/limits" {
			t.Error("usage check must be read-only")
		}
		fmt.Fprint(w, `{"data":{"current":{"monthlyUsageUsd":5.012},"limits":{"maxMonthlyUsageUsd":19}}}`)
	}))
	defer server.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = server.URL
	used, limit, err := a.MonthlyUsage(context.Background())
	if err != nil || used != 5.012 || limit != 19 {
		t.Fatal(used, limit, err)
	}
}

func TestSearchMissingEmployerDoesNotDiscardReadableJobs(t *testing.T) {
	good := searchRow{ID: "12345", URL: "https://www.linkedin.com/jobs/view/12345/", Title: "Engineer", Company: "Example", Location: "Dhaka, Bangladesh", Description: "Build Go APIs"}
	bad := good
	bad.ID = "12346"
	bad.URL = "https://www.linkedin.com/jobs/view/12346/"
	bad.Company = ""
	jobs, err := parseSearchRows([]searchRow{good, bad})
	if err != nil || len(jobs) != 2 || jobs[0].Unreadable || !jobs[1].Unreadable || jobs[1].ExternalID != "12346" || jobs[1].Company != "" || jobs[1].Description != "" {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	if _, err := parseSearchRows([]searchRow{bad}); err == nil {
		t.Fatal("a wholly unreadable batch looked successful")
	}
	bad.ID = "999"
	if _, err := parseSearchRows([]searchRow{good, bad}); err == nil {
		t.Fatal("native identity mismatch was silently ignored")
	}
}

func TestSearchRowsKeepOldActiveButNeverClosedJobs(t *testing.T) {
	old := searchRow{ID: "12345", URL: "https://www.linkedin.com/jobs/view/12345/", Title: "Junior Full Stack Developer", Company: "Example", Location: "Bangladesh", Description: "Build software", Published: "2024-01-01", State: "OPEN"}
	closed := old
	closed.ID = "12346"
	closed.URL = "https://www.linkedin.com/jobs/view/12346/"
	closed.State = " closed "
	jobs, err := parseSearchRows([]searchRow{closed, old, old})
	if err != nil || len(jobs) != 1 || jobs[0].ExternalID != "12345" || jobs[0].PostedAt == nil || jobs[0].PostedAt.Year() != 2024 {
		t.Fatalf("old active / closed / duplicate handling: %+v %v", jobs, err)
	}
}

func TestOverlappingSearchesPreferCompleteMetadata(t *testing.T) {
	complete := searchRow{ID: "12345", URL: "https://www.linkedin.com/jobs/view/12345/", Title: "Full-stack Developer", Company: "Example", Location: "Bangladesh", Description: "Full source body"}
	incomplete := complete
	incomplete.Company = ""
	for _, rows := range [][]searchRow{{incomplete, complete, incomplete}, {complete, incomplete, complete}} {
		jobs, err := parseSearchRows(rows)
		if err != nil || len(jobs) != 1 || jobs[0].Unreadable || jobs[0].Company != "Example" || !strings.Contains(jobs[0].Description, "Full source body") {
			t.Fatalf("overlapping slices lost readable job: %+v %v", jobs, err)
		}
	}
}

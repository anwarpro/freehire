package linkedinfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSearchJobsUsesBoundedRegionalInput(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	locations := SearchLocations(now)
	starts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sensitive-token" {
			t.Error("missing header authentication")
		}
		switch r.URL.Path {
		case "/acts/" + searchActor + "/runs":
			starts++
			q := r.URL.Query()
			if q.Get("maxTotalChargeUsd") != "0.10" || q.Get("maxItems") != "60" || q.Get("timeout") != "180" || q.Get("restartOnError") != "false" {
				t.Error("unbounded paid search", q)
			}
			var input struct {
				Locations      []string `json:"locations"`
				Titles         []string `json:"titles"`
				Rows           int      `json:"rows"`
				Published      string   `json:"publishedAt"`
				CompanyProfile bool     `json:"companyProfile"`
				Enrich         bool     `json:"enrichCompany"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
			}
			if len(input.Locations) != 3 || input.Locations[0] != "Bangladesh" || input.Locations[1] != locations[1] || input.Locations[2] != locations[2] || input.Rows != 20 || len(input.Titles) != 1 || input.Published != "r604800" || input.CompanyProfile || input.Enrich {
				t.Errorf("wrong search input: %+v", input)
			}
			fmt.Fprint(w, `{"data":{"id":"search1","status":"SUCCEEDED","defaultDatasetId":"jobs1"}}`)
		case "/datasets/jobs1/items":
			fmt.Fprint(w, `[{"id":"12345","jobUrl":"https://www.linkedin.com/jobs/view/12345/","title":"Software Engineer","companyName":"Example","description":"Build APIs","location":"Dhaka, Bangladesh","publishedAt":"2026-12-15T00:00:00Z"}]`)
		default:
			t.Error("unexpected request", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = server.URL
	jobs, err := a.SearchJobs(context.Background(), now)
	if err != nil || len(jobs) != 1 || jobs[0].ExternalID != "12345" || jobs[0].PostedAt == nil || starts != 1 {
		t.Fatalf("%+v %v starts=%d", jobs, err, starts)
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
	if _, err = parseSearchRows(make([]searchRow, 61)); err == nil {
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

package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const glassdoorFixture = `[{"status": "ok", "jobId": "1010174027691", "title": "Backend Developer", "company": {"name": "Example Ltd"}, "location": "Remote, United States", "url": null, "applyUrl": "https://www.glassdoor.com/partner/jobListing.htm?jobListingId=1010174027691", "descriptionHtml": "<p>Build Go APIs.</p><script>bad()</script>"}]`

func TestGlassdoorMappingAndRefusal(t *testing.T) {
	var rows []glassdoorRow
	if err := json.Unmarshal([]byte(glassdoorFixture), &rows); err != nil {
		t.Fatal(err)
	}
	jobs, err := parseGlassdoorRows(append(rows, rows...))
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Backend Developer" || j.Company != "Example Ltd" || strings.Contains(j.Description, "<script") || !strings.Contains(j.Description, "Build Go APIs.") || j.Remote || j.PostedAt != nil {
		t.Fatalf("field parity: %+v", j)
	}
	if _, err := parseGlassdoorRows(nil); err == nil {
		t.Fatal("empty output must not masquerade as a verified empty source")
	}
	if _, err := parseGlassdoorRows(make([]glassdoorRow, 21)); err == nil {
		t.Fatal("overflow accepted")
	}
	rows[0].Company.Name = ""
	if _, err := parseGlassdoorRows(rows); err == nil {
		t.Fatal("incomplete output accepted")
	}
}
func TestGlassdoorPaidWire(t *testing.T) {
	t.Setenv("APIFY_TOKEN", "test-token")
	starts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.URL.Query().Has("token") {
			t.Error("credentials not confined to authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/acts/"):
			starts++
			if r.URL.Query().Get("maxTotalChargeUsd") != "0.10" || r.URL.Query().Get("maxItems") != "20" || r.URL.Query().Get("restartOnError") != "false" {
				t.Error("missing remote budget bounds")
			}
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if input["includeDescription"] != true || input["salarySummary"] != false {
				t.Error("full-body mode or summary bound lost")
			}
			if input["maxItems"] != float64(20) && input["maxTotalJobs"] != float64(20) {
				t.Error("missing actor item bound")
			}
			w.Write([]byte(`{"data":{"id":"run1","status":"SUCCEEDED","defaultDatasetId":"data1"}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/"):
			if r.URL.Query().Get("limit") != "21" {
				t.Error("missing overflow sentinel")
			}
			w.Write([]byte(glassdoorFixture))
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	source := NewGlassdoor().(glassdoor)
	source.api = NewApifyTransport(server.Client(), server.URL, "test-token")
	jobs, err := source.Fetch(context.Background(), CompanyEntry{})
	if err != nil || len(jobs) != 1 || starts != 1 {
		t.Fatalf("jobs=%v starts=%d err=%v", jobs, starts, err)
	}
	if _, ok := any(source).(selfClosing); !ok {
		t.Fatal("bounded search must not earn stale closure")
	}
}

func TestGlassdoorRejectsSnippetOnlyAndStatusRows(t *testing.T) {
	var rows []glassdoorRow
	json.Unmarshal([]byte(glassdoorFixture), &rows)
	rows[0].HTML = ""
	rows[0].Text = ""
	if _, err := parseGlassdoorRows(rows); err == nil {
		t.Fatal("listing without full body accepted")
	}
	json.Unmarshal([]byte(glassdoorFixture), &rows)
	rows[0].Status = "salary_summary"
	if _, err := parseGlassdoorRows(rows); err == nil {
		t.Fatal("summary accepted as a job")
	}
}

func TestGlassdoorMissingCompanyIsHeldWithoutDiscardingOtherJobs(t *testing.T) {
	var rows []glassdoorRow
	json.Unmarshal([]byte(glassdoorFixture), &rows)
	bad := rows[0]
	bad.ID = "1010174027692"
	bad.Company.Name = ""
	jobs, err := parseGlassdoorRows(append(rows, bad))
	if err != nil || len(jobs) != 2 || jobs[0].Unreadable || !jobs[1].Unreadable || jobs[1].Company != "" || jobs[1].Description != "" {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
}

package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const googlejobsFixture = `[{"job_id": "native-job-1", "title": "Backend Developer", "company_name": "Example Ltd", "location": "Dhaka, Bangladesh", "description": "Build Go APIs.\nSalary <negotiable>", "share_link": "https://www.google.com/search?q=jobs&htidocid=doc1"}]`

func TestGoogleJobsMappingAndRefusal(t *testing.T) {
	var rows []googleJobsRow
	if err := json.Unmarshal([]byte(googlejobsFixture), &rows); err != nil {
		t.Fatal(err)
	}
	jobs, err := parseGoogleJobsRows(append(rows, rows...))
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Backend Developer" || j.Company != "Example Ltd" || strings.Contains(j.Description, "<script") || !strings.Contains(j.Description, "Build Go APIs.") || j.Remote || j.PostedAt != nil {
		t.Fatalf("field parity: %+v", j)
	}
	if _, err := parseGoogleJobsRows(nil); err == nil {
		t.Fatal("empty output must not masquerade as a verified empty source")
	}
	if _, err := parseGoogleJobsRows(make([]googleJobsRow, 21)); err == nil {
		t.Fatal("overflow accepted")
	}
	rows[0].Company = ""
	if _, err := parseGoogleJobsRows(rows); err == nil {
		t.Fatal("incomplete output accepted")
	}
}
func TestGoogleJobsPaidWire(t *testing.T) {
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
			if input["maxItems"] != float64(20) && input["num_results"] != float64(20) {
				t.Error("missing actor item bound")
			}
			w.Write([]byte(`{"data":{"id":"run1","status":"SUCCEEDED","defaultDatasetId":"data1"}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/"):
			if r.URL.Query().Get("limit") != "21" {
				t.Error("missing overflow sentinel")
			}
			w.Write([]byte(googlejobsFixture))
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	source := NewGoogleJobs().(googlejobs)
	source.api = NewApifyTransport(server.Client(), server.URL, "test-token")
	jobs, err := source.Fetch(context.Background(), CompanyEntry{})
	if err != nil || len(jobs) != 1 || starts != 1 {
		t.Fatalf("jobs=%v starts=%d err=%v", jobs, starts, err)
	}
	if _, ok := any(source).(selfClosing); !ok {
		t.Fatal("bounded search must not earn stale closure")
	}
}

func TestGoogleJobsStableIdentityAndUnsafeLinks(t *testing.T) {
	var rows []googleJobsRow
	json.Unmarshal([]byte(googlejobsFixture), &rows)
	jobs, err := parseGoogleJobsRows(rows)
	if err != nil || jobs[0].ExternalID != "native-job-1" || jobs[0].URL != "https://www.google.com/search?htidocid=doc1&q=jobs" {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
	rows[0].ShareLink = "https://www.google.com/search?q=generic"
	if _, err := parseGoogleJobsRows(rows); err == nil {
		t.Fatal("generic search accepted as a job")
	}
	rows[0].ShareLink = "https://google.com.attacker.invalid/search?htidocid=doc1"
	if _, err := parseGoogleJobsRows(rows); err == nil {
		t.Fatal("foreign share link accepted")
	}
}

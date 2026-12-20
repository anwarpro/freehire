package sources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const indeedFixture = `[{"id": "cd84b0a277f6128d", "url": "https://www.indeed.com/viewjob?jk=cd84b0a277f6128d", "positionName": "Backend Developer", "company": "Example Ltd", "location": "Remote, India", "descriptionHTML": "<p>Build Go APIs.</p><script>bad()</script>"}]`

func TestIndeedMappingAndRefusal(t *testing.T) {
	var rows []indeedRow
	if err := json.Unmarshal([]byte(indeedFixture), &rows); err != nil {
		t.Fatal(err)
	}
	jobs, err := parseIndeedRows(append(rows, rows...))
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Backend Developer" || j.Company != "Example Ltd" || strings.Contains(j.Description, "<script") || !strings.Contains(j.Description, "Build Go APIs.") || j.Remote || j.PostedAt != nil {
		t.Fatalf("field parity: %+v", j)
	}
	if _, err := parseIndeedRows(nil); err == nil {
		t.Fatal("empty output must not masquerade as a verified empty source")
	}
	if _, err := parseIndeedRows(make([]indeedRow, indeedMaxRows+1)); err == nil {
		t.Fatal("overflow accepted")
	}
	rows[0].Company = ""
	if _, err := parseIndeedRows(rows); err == nil {
		t.Fatal("incomplete output accepted")
	}
}
func TestIndeedPaidWire(t *testing.T) {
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
			if r.URL.Query().Get("maxTotalChargeUsd") != "0.10" || r.URL.Query().Get("maxItems") != "40" || r.URL.Query().Get("restartOnError") != "false" {
				t.Error("missing remote budget bounds")
			}
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			urls, ok := input["startUrls"].([]any)
			if !ok || len(urls) != 1 || urls[0].(map[string]any)["url"] != "https://www.indeed.com/viewjob?jk=0123456789abcdef" {
				t.Error("known jobs are not revalidated with discovery")
			}
			if input["maxItems"] != float64(20) && input["maxItemsPerSearch"] != float64(20) {
				t.Error("missing actor item bound")
			}
			w.Write([]byte(`{"data":{"id":"run1","status":"SUCCEEDED","defaultDatasetId":"data1"}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/datasets/"):
			if r.URL.Query().Get("limit") != "41" {
				t.Error("missing overflow sentinel")
			}
			w.Write([]byte(indeedFixture))
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	source := NewIndeedWithRevalidation([]string{"0123456789abcdef"}).(indeed)
	source.api = NewApifyTransport(server.Client(), server.URL, "test-token")
	jobs, err := source.Fetch(context.Background(), CompanyEntry{})
	if err != nil || len(jobs) != 1 || starts != 1 {
		t.Fatalf("jobs=%v starts=%d err=%v", jobs, starts, err)
	}
	if _, ok := any(source).(selfClosing); !ok {
		t.Fatal("bounded search must not earn stale closure")
	}
}

func TestIndeedExplicitExpiryRequiresMatchingNativeIdentity(t *testing.T) {
	live := indeedRow{ID: "cd84b0a277f6128d", URL: "https://www.indeed.com/viewjob?jk=cd84b0a277f6128d", Title: "Engineer", Company: "Example", Location: "Remote", Text: "Full source body"}
	expired := indeedRow{ID: live.ID, URL: live.URL, Expired: true}
	for _, rows := range [][]indeedRow{{expired}, {live, expired}, {expired, live}} {
		jobs, err := parseIndeedRows(rows)
		if err != nil || len(jobs) != 1 || !jobs[0].Removed || jobs[0].Description != "" {
			t.Fatalf("expiry lost or reopened by stale copy: %+v %v", jobs, err)
		}
	}
	expired.URL = "https://www.indeed.com/viewjob?jk=0123456789abcdef"
	if _, err := parseIndeedRows([]indeedRow{expired}); err == nil {
		t.Fatal("mismatched identity could close another job")
	}
	expired.URL = live.URL
	expired.Expired = false
	if _, err := parseIndeedRows([]indeedRow{expired}); err == nil {
		t.Fatal("missing metadata became an unproven removal")
	}
}

func TestIndeedReviewedLabelsStayBoundToNativeIDAndExpectedProvider(t *testing.T) {
	labels, err := indeedCompanyLabels(`{"cd84b0a277f6128d":{"provider":"Agency account","display":"Verified display employer"}}`)
	if err != nil {
		t.Fatal(err)
	}
	row := indeedRow{ID: "cd84b0a277f6128d", URL: "https://www.indeed.com/viewjob?jk=cd84b0a277f6128d", Title: "Engineer", Company: "Agency account", Location: "Remote", Text: "Full body"}
	jobs, err := parseIndeedRowsWithLabels([]indeedRow{row}, labels)
	if err != nil || jobs[0].Company != "Verified display employer" {
		t.Fatalf("reviewed source label not applied: %+v %v", jobs, err)
	}
	row.Company = "A later provider correction"
	jobs, err = parseIndeedRowsWithLabels([]indeedRow{row}, labels)
	if err != nil || jobs[0].Company != row.Company {
		t.Fatal("reviewed label followed an unrelated future change", jobs, err)
	}
	for _, raw := range []string{`{bad`, `{"not-native":{"provider":"A","display":"B"}}`, `{"cd84b0a277f6128d":{"provider":"A","display":""}}`, `{"cd84b0a277f6128d":{"provider":"A","display":"bad\nname"}}`} {
		if _, err := indeedCompanyLabels(raw); err == nil {
			t.Fatalf("invalid correction accepted %q", raw)
		}
	}
}

func TestIndeedRefreshBoundsBeforePaidStart(t *testing.T) {
	source := NewIndeedWithRevalidation(make([]string, IndeedRevalidationLimit+1))
	if _, err := source.Fetch(context.Background(), CompanyEntry{}); err == nil {
		t.Fatal("unbounded tracked list accepted")
	}
	for _, u := range []string{"https://evil.test/viewjob?jk=cd84b0a277f6128d", "https://www.indeed.com/viewjob?jk=wrong", "http://www.indeed.com/viewjob?jk=cd84b0a277f6128d"} {
		if IndeedJobID(u) != "" {
			t.Fatal("unsafe identity", u)
		}
	}
}

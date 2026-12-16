package linkedinfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const companyTarget = "https://www.linkedin.com/company/talent-mesh-tech/posts/"
const groupTarget = "https://www.linkedin.com/groups/40257012/"

func testApifyConfig() Config {
	return Config{Settings: Settings{Provider: "apify", Configured: true, MaxPosts: 20, MaxChargeUSD: 0.10, IntervalHours: 6}, token: "sensitive-token"}
}
func fixtureApify(t *testing.T, group bool, output string, rows string, status string) *Apify {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer sensitive-token" || r.URL.Query().Get("token") != "" {
			t.Error("credentials must use the authorization header")
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/acts/"):
			if r.Method != "POST" || r.URL.Query().Get("maxTotalChargeUsd") != "0.10" || r.URL.Query().Get("timeout") != "60" || r.URL.Query().Get("memory") != "256" || r.URL.Query().Get("restartOnError") != "false" {
				t.Error("unbounded actor start")
			}
			var input map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if string(input["maxItems"]) != "20" {
				t.Error("missing input cap")
			}
			expected := companyActor
			key := "companies"
			if group {
				expected = groupActor
				key = "startUrls"
				if string(input["includeSeen"]) != "true" {
					t.Error("provider history must not suppress retries or edits")
				}
			}
			if !group && string(input["companies"]) != `["https://www.linkedin.com/company/talent-mesh-tech/"]` {
				t.Error("company actor must receive a company root URL, not its posts page")
			}
			if r.URL.Path != "/acts/"+expected+"/runs" || len(input[key]) == 0 {
				t.Error("wrong actor or source input")
			}
			_, _ = fmt.Fprintf(w, `{"data":{"id":"run123","status":%q,"defaultDatasetId":"dataset123","defaultKeyValueStoreId":"store123"}}`, status)
		case r.URL.Path == "/key-value-stores/store123/records/OUTPUT":
			_, _ = w.Write([]byte(output))
		case r.URL.Path == "/datasets/dataset123/items":
			_, _ = w.Write([]byte(rows))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	a := NewApify(testApifyConfig())
	a.baseURL = srv.URL
	return a
}

const companyRows = `[{"companyUrl":"https://www.linkedin.com/company/talent-mesh-tech/","url":"https://www.linkedin.com/posts/talent-mesh-tech_hiring-activity-12345-ABcd?trk=feed","text":"Hiring Python developers in Dhaka","articleUrls":["https://example.test/apply"],"postedAt":"2026-12-01T05:00:00Z","postedAtIsEstimated":false}]`

func TestApifyCompanyPostsKeepIdentityAndDate(t *testing.T) {
	a := fixtureApify(t, false, `{"usedExample":false,"status":"success"}`, companyRows, "SUCCEEDED")
	posts, err := a.FetchPosts(context.Background(), companyTarget)
	if err != nil || len(posts) != 1 || posts[0].ID != "12345" || posts[0].URL != "https://www.linkedin.com/feed/update/urn:li:activity:12345/" || posts[0].PostedAt == nil || !strings.Contains(posts[0].Text, "https://example.test/apply") {
		t.Fatalf("%+v %v", posts, err)
	}
}
func TestApifyGroupPostsAndEmptyStatuses(t *testing.T) {
	cases := []struct {
		name, rows string
		count      int
		fail       bool
	}{
		{"public", `[{"groupUrl":"https://www.linkedin.com/groups/40257012/","postUrl":"https://www.linkedin.com/feed/update/urn:li:activity:45678/","text":"Hiring React engineers","status":"ok"}]`, 1, false},
		{"group permalink", `[{"groupUrl":"https://www.linkedin.com/groups/40257012/","postUrl":"https://www.linkedin.com/feed/update/urn:li:groupPost:40257012-45678","text":"Hiring React engineers","status":"delivered"},{"targetUrl":"https://www.linkedin.com/groups/40257012/","status":"input_note"}]`, 1, false},
		{"wrong group permalink", `[{"groupUrl":"https://www.linkedin.com/groups/40257012/","postUrl":"https://www.linkedin.com/feed/update/urn:li:groupPost:99999-45678","text":"Hiring","status":"delivered"}]`, 0, true},
		{"no posts", `[{"groupUrl":"https://www.linkedin.com/groups/40257012/","status":"no_data"}]`, 0, false},
		{"private", `[{"targetUrl":"https://www.linkedin.com/groups/40257012/","status":"group_private"}]`, 0, true},
		{"unavailable", `[{"targetUrl":"https://www.linkedin.com/groups/40257012/","status":"feed_unavailable"}]`, 0, true},
		{"budget", `[{"targetUrl":"https://www.linkedin.com/groups/40257012/","status":"skipped_budget"}]`, 0, true},
		{"unattributed empty", `[{"status":"no_data"}]`, 0, true},
		{"unknown", `[{"status":"unexpected_result"}]`, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := fixtureApify(t, true, "", tc.rows, "SUCCEEDED")
			posts, err := a.FetchPosts(context.Background(), groupTarget)
			if (err != nil) != tc.fail || len(posts) != tc.count {
				t.Fatalf("%+v %v", posts, err)
			}
		})
	}
}
func TestApifyRefusesExamplesWrongSourcesAndUnsafeOutput(t *testing.T) {
	cases := []struct{ name, output, rows, status string }{
		{"sample", `{"usedExample":true}`, companyRows, "SUCCEEDED"},
		{"partial", `{"status":"partial"}`, companyRows, "SUCCEEDED"},
		{"no results", `{"status":"no_results"}`, `[]`, "SUCCEEDED"},
		{"wrong company", `{}`, strings.ReplaceAll(companyRows, "talent-mesh-tech/", "another-company/"), "SUCCEEDED"},
		{"no attribution", `{}`, `[{"url":"https://www.linkedin.com/feed/update/urn:li:activity:1/","text":"Hiring"}]`, "SUCCEEDED"},
		{"untrusted URL", `{}`, strings.ReplaceAll(companyRows, "https://www.linkedin.com/posts/", "https://attacker.test/posts/"), "SUCCEEDED"},
		{"invalid body", `{}`, `not JSON`, "SUCCEEDED"},
		{"empty dataset", `{}`, `[]`, "SUCCEEDED"},
		{"failed run", `{}`, companyRows, "FAILED"},
		{"remote timeout", `{}`, companyRows, "TIMED-OUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := fixtureApify(t, false, tc.output, tc.rows, tc.status)
			if posts, err := a.FetchPosts(context.Background(), companyTarget); err == nil || len(posts) > 0 {
				t.Fatalf("accepted invalid data %+v %v", posts, err)
			}
		})
	}
}
func TestApifyStartIsNotRetriedAndSecretsAreRedacted(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(503)
		_, _ = w.Write([]byte("sensitive-token"))
	}))
	defer srv.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = srv.URL
	_, err := a.FetchPosts(context.Background(), companyTarget)
	if err == nil || strings.Contains(err.Error(), "sensitive-token") || calls.Load() != 1 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}
func TestApifyCancellationAbortsRemoteRun(t *testing.T) {
	var aborted atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/acts/") {
			_, _ = w.Write([]byte(`{"data":{"id":"run123","status":"RUNNING"}}`))
			return
		}
		if r.URL.Path == "/actor-runs/run123/abort" && r.Method == "POST" {
			aborted.Store(true)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := a.FetchPosts(ctx, companyTarget); err == nil || !aborted.Load() {
		t.Fatalf("aborted=%t err=%v", aborted.Load(), err)
	}
}
func TestApifyOutputLimitsDeduplicationAndDates(t *testing.T) {
	rows := []apifyRow{{CompanyURL: companyTarget, URL: "https://www.linkedin.com/feed/update/urn:li:activity:1/", Text: "Hiring", PostedAt: "2026-12-01T00:00:00Z", Estimated: true}}
	posts, err := parseApifyRows(append(rows, rows...), companyTarget, false, 1)
	if err != nil || len(posts) != 1 || posts[0].PostedAt != nil {
		t.Fatalf("%+v %v", posts, err)
	}
	rows = append(rows, apifyRow{CompanyURL: companyTarget, URL: "https://www.linkedin.com/feed/update/urn:li:activity:2/", Text: "Hiring"})
	if _, err = parseApifyRows(rows, companyTarget, false, 1); err == nil {
		t.Fatal("post limit was ignored")
	}
}
func TestApifyConfigurationAndCadence(t *testing.T) {
	for _, key := range []string{"APIFY_TOKEN", "LINKEDIN_FEED_PROVIDER", "LINKEDIN_APIFY_MAX_POSTS", "LINKEDIN_APIFY_MAX_CHARGE_USD", "LINKEDIN_FEED_INTERVAL_HOURS"} {
		t.Setenv(key, "")
	}
	c, err := LoadConfig()
	if err != nil || c.Configured || c.Provider != "apify" {
		t.Fatal(c.Settings, err)
	}
	t.Setenv("APIFY_TOKEN", "sensitive-token")
	c, err = LoadConfig()
	if err != nil || !c.Configured {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(c)
	if strings.Contains(string(encoded), "sensitive-token") {
		t.Fatal("credential leaked through config JSON")
	}
	now := time.Now()
	if !c.Due(time.Time{}, now) || c.Due(now.Add(-time.Hour), now) || !c.Due(now.Add(-24*time.Hour), now) {
		t.Fatal("cadence did not bound repeat runs")
	}
	for key, value := range map[string]string{"LINKEDIN_FEED_PROVIDER": "other", "LINKEDIN_APIFY_MAX_POSTS": "0", "LINKEDIN_APIFY_MAX_CHARGE_USD": "NaN", "LINKEDIN_FEED_INTERVAL_HOURS": "1"} {
		t.Setenv(key, value)
		if _, err = LoadConfig(); err == nil {
			t.Fatalf("accepted %s=%s", key, value)
		}
		t.Setenv(key, "")
	}
}

func TestApifyPollsUntilRunSucceeds(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/acts/"):
			_, _ = w.Write([]byte(`{"data":{"id":"run123","status":"RUNNING"}}`))
		case r.URL.Path == "/actor-runs/run123":
			polls.Add(1)
			if r.URL.Query().Get("waitForFinish") != "5" {
				t.Error("polling must use bounded server waits")
			}
			_, _ = w.Write([]byte(`{"data":{"id":"run123","status":"SUCCEEDED","defaultDatasetId":"dataset123","defaultKeyValueStoreId":"store123"}}`))
		case r.URL.Path == "/key-value-stores/store123/records/OUTPUT":
			_, _ = w.Write([]byte(`{"status":"success"}`))
		case r.URL.Path == "/datasets/dataset123/items":
			_, _ = w.Write([]byte(companyRows))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	a := NewApify(testApifyConfig())
	a.baseURL = srv.URL
	posts, err := a.FetchPosts(context.Background(), companyTarget)
	if err != nil || len(posts) != 1 || polls.Load() != 1 {
		t.Fatalf("posts=%+v polls=%d err=%v", posts, polls.Load(), err)
	}
}

func TestApifyCompanyBareActivitySlug(t *testing.T) {
	rows := strings.ReplaceAll(companyRows, "talent-mesh-tech_hiring-activity-12345-ABcd", "talent-mesh-tech_activity-12345-ABcd")
	a := fixtureApify(t, false, `{"usedExample":false,"status":"success"}`, rows, "SUCCEEDED")
	posts, err := a.FetchPosts(context.Background(), companyTarget)
	if err != nil || len(posts) != 1 || posts[0].ID != "12345" || posts[0].URL != "https://www.linkedin.com/feed/update/urn:li:activity:12345/" {
		t.Fatalf("%+v %v", posts, err)
	}
}

package facebookfeed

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

const target = "https://www.facebook.com/groups/findwebdeveloperbd/"
const validRows = `[{"inputUrl":"https://www.facebook.com/groups/findwebdeveloperbd","facebookId":"1371141593218964","url":"https://www.facebook.com/groups/findwebdeveloperbd/permalink/3044177932581980/?ref=share","legacyId":"3044177932581980","time":"2026-11-30T13:07:18.000Z","text":"WE ARE HIRING | FRONTEND DEVELOPER\nReact.js | Vue.js | Next.js\nLocation: Dhaka","attachments":[{"ocrText":"May be a graphic of text"}]}]`

func TestNormalizeGroupURLs(t *testing.T) {
	for _, raw := range []string{target, "https://m.facebook.com/groups/FindWebDeveloperBD?ref=share", "https://facebook.com/groups/findwebdeveloperbd/#about"} {
		got, err := NormalizeURL(raw)
		if err != nil || got != target {
			t.Fatalf("%q: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"http://facebook.com/groups/test", "https://facebook.com.evil.test/groups/test", "https://facebook.com@evil.test/groups/test", "https://facebook.com:443/groups/test", "https://facebook.com/groups/test/posts/123", "https://facebook.com/groups/test%2Fother/", "https://facebook.com/company/test", "javascript:alert(1)"} {
		if _, err := NormalizeURL(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
func TestLiveContractAndImageLimitations(t *testing.T) {
	var rows []apifyRow
	if err := json.Unmarshal([]byte(validRows), &rows); err != nil {
		t.Fatal(err)
	}
	rows = append(rows, rows[0], apifyRow{InputURL: target, URL: target + "posts/999/", Attachments: []json.RawMessage{json.RawMessage(`{"ocrText":"May be an image of text"}`)}})
	posts, unreadable, err := parseApifyRows(rows, target)
	if err != nil || len(posts) != 2 || unreadable != 1 {
		t.Fatalf("%+v %d %v", posts, unreadable, err)
	}
	if posts[0].ID != "3044177932581980" || posts[0].URL != target+"posts/3044177932581980/" || posts[0].PostedAt == nil || strings.Contains(posts[0].Text, "May be") {
		t.Fatal(posts[0])
	}
	if !posts[1].Unreadable {
		t.Fatal("image-only post hidden as non-vacancy")
	}
}
func TestRejectUnattributedPrivateAndWrongSourceRows(t *testing.T) {
	for _, body := range []string{`[]`, `[{"error":"private"}]`, strings.Replace(validRows, "findwebdeveloperbd\"", "othergroup\"", 1), strings.Replace(validRows, "2026-11-30T13:07:18.000Z", "yesterday", 1), strings.Replace(validRows, "/permalink/3044177932581980/", "/permalink/123/", 1)} {
		var rows []apifyRow
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatal(err)
		}
		if _, _, err := parseApifyRows(rows, target); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}
func TestApifyBoundedStartPollAndDataset(t *testing.T) {
	starts := 0
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" || r.URL.Query().Has("token") {
			t.Error("credential transport")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/acts/" + groupActor + "/runs":
			starts++
			if r.Method != "POST" || r.URL.Query().Get("maxTotalChargeUsd") != "0.50" || r.URL.Query().Get("timeout") != "120" || r.URL.Query().Get("restartOnError") != "false" {
				t.Error("unbounded paid request")
			}
			var in struct {
				StartURLs []struct {
					URL string `json:"url"`
				} `json:"startUrls"`
				Limit int    `json:"resultsLimit"`
				Order string `json:"viewOption"`
				Since string `json:"onlyPostsNewerThan"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			if len(in.StartURLs) != 1 || in.StartURLs[0].URL != target || in.Limit != 50 || in.Order != "CHRONOLOGICAL" || in.Since == "" {
				t.Error("wrong source/input")
			}
			fmt.Fprint(w, `{"data":{"id":"run1","status":"RUNNING"}}`)
		case "/actor-runs/run1":
			polls++
			fmt.Fprint(w, `{"data":{"id":"run1","status":"SUCCEEDED","defaultDatasetId":"dataset1"}}`)
		case "/datasets/dataset1/items":
			fmt.Fprint(w, validRows)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	a := NewApify(Config{Settings: Settings{MaxPosts: 50, MaxChargeUSD: .5}, token: "test-secret"})
	a.baseURL = srv.URL
	result, err := a.FetchPosts(context.Background(), target, time.Now().Add(-time.Hour))
	if err != nil || len(result.Posts) != 1 || !result.Complete || result.RunID != "run1" || starts != 1 || polls != 1 {
		t.Fatalf("%+v starts=%d polls=%d %v", result, starts, polls, err)
	}
}
func TestPaidStartsAreNeverRetriedOrErrorsEchoed(t *testing.T) {
	starts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		starts++
		w.WriteHeader(500)
		fmt.Fprint(w, "sensitive-provider-body")
	}))
	defer srv.Close()
	a := NewApify(Config{Settings: Settings{MaxPosts: 50, MaxChargeUSD: .5}, token: "test-secret"})
	a.baseURL = srv.URL
	_, err := a.FetchPosts(context.Background(), target, time.Now())
	if starts != 1 || err == nil || strings.Contains(err.Error(), "sensitive-provider-body") {
		t.Fatalf("starts=%d %v", starts, err)
	}
}
func TestConfigAndOverlap(t *testing.T) {
	t.Setenv("APIFY_TOKEN", "test-secret")
	c, err := LoadConfig()
	if err != nil || !c.Configured {
		t.Fatal(c, err)
	}
	b, _ := json.Marshal(c.Settings)
	if strings.Contains(string(b), "test-secret") {
		t.Fatal("secret exposed")
	}
	now := time.Now()
	if Since(time.Time{}, now) != now.Add(-7*24*time.Hour) || Since(now, now) != now.Add(-2*time.Hour) {
		t.Fatal("wrong window")
	}
	if c.Due(now, now.Add(time.Hour)) || !c.Due(now, now.Add(24*time.Hour)) {
		t.Fatal("wrong cooldown")
	}
	for _, value := range []string{"NaN", "Inf", "0", "-1", "6", "invalid"} {
		t.Setenv("FACEBOOK_APIFY_MAX_CHARGE_USD", value)
		if _, err = LoadConfig(); err == nil {
			t.Errorf("accepted cap %q", value)
		}
	}
}

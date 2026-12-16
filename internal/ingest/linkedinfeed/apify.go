package linkedinfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const companyActor = "automatic~linkedin-company-posts-scraper"
const groupActor = "steadyfetch~linkedin-group-posts-scraper"
const apifyURL = "https://api.apify.com/v2"
const maxResponseBytes = 4 << 20

// Apify uses start/poll/dataset requests, never a retry of the paid start request.
// The remote timeout and charge cap still apply if the local worker disconnects.
type Apify struct {
	config  Config
	client  *http.Client
	baseURL string
}

func NewApify(c Config) *Apify {
	return &Apify{config: c, baseURL: apifyURL, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type actorRun struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Dataset string `json:"defaultDatasetId"`
	Store   string `json:"defaultKeyValueStoreId"`
}
type runResponse struct {
	Data actorRun `json:"data"`
}

var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (a *Apify) request(ctx context.Context, method, path string, input any, out any) error {
	var body io.Reader
	if input != nil {
		b, e := json.Marshal(input)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, a.baseURL+path, body)
	if e != nil {
		return fmt.Errorf("Apify request could not be prepared")
	}
	req.Header.Set("Authorization", "Bearer "+a.config.token)
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := a.client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Apify request failed; check connectivity (the start request is not retried)")
	}
	defer res.Body.Close()
	// Do not echo remote bodies: provider errors may contain credentials or inputs.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Apify HTTP %d; check the API token, actor permissions, account credit and run limits", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if e != nil {
		return fmt.Errorf("Apify response could not be read")
	}
	if len(b) > maxResponseBytes {
		return fmt.Errorf("Apify response exceeds the 4 MiB limit")
	}
	if out == nil {
		return nil
	}
	if e = json.Unmarshal(b, out); e != nil {
		return fmt.Errorf("Apify returned an invalid JSON response")
	}
	return nil
}

func (a *Apify) FetchPosts(ctx context.Context, raw string) (posts []Post, err error) {
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	target, e := NormalizeURL(raw)
	if e != nil {
		return nil, e
	}
	if a.config.token == "" {
		return nil, fmt.Errorf("configure APIFY_TOKEN to collect LinkedIn posts through Apify")
	}
	actor := companyActor
	input := map[string]any{"companies": []string{strings.TrimSuffix(target, "posts/")}, "maxPostsPerCompany": a.config.MaxPosts, "maxItems": a.config.MaxPosts, "historyDepth": "recent"}
	group := strings.Contains(target, "/groups/")
	if group {
		actor = groupActor
		input = map[string]any{"startUrls": []string{target}, "postsPerTarget": a.config.MaxPosts, "maxItems": a.config.MaxPosts, "includeSeen": true, "includeReposts": true}
	}
	run, e := a.run(ctx, actor, input, a.config.MaxChargeUSD, 60, 256, a.config.MaxPosts)
	if e != nil {
		return nil, e
	}
	if !group {
		if !resourceID.MatchString(run.Store) {
			return nil, fmt.Errorf("Apify company run has no output summary")
		}
		var summary struct {
			UsedExample bool   `json:"usedExample"`
			Status      string `json:"status"`
		}
		if e = a.request(ctx, http.MethodGet, "/key-value-stores/"+run.Store+"/records/OUTPUT", nil, &summary); e != nil {
			return nil, e
		}
		if summary.UsedExample {
			return nil, fmt.Errorf("Apify returned example data instead of the requested company")
		}
		switch summary.Status {
		case "partial", "no_results", "error", "failed":
			return nil, fmt.Errorf("Apify company output reports %s; inspect the run in Apify Console", summary.Status)
		}
	}
	var rows []apifyRow
	// Keep status/summary rows too; filtering them out would hide a private group.
	if e = a.request(ctx, http.MethodGet, "/datasets/"+run.Dataset+"/items?format=json&limit=100", nil, &rows); e != nil {
		return nil, e
	}
	return parseApifyRows(rows, target, group, a.config.MaxPosts)
}

type apifyRow struct {
	URL         string   `json:"url"`
	PostURL     string   `json:"postUrl"`
	Text        string   `json:"text"`
	ArticleURLs []string `json:"articleUrls"`
	ArticleLink string   `json:"articleLink"`
	CompanyURL  string   `json:"companyUrl"`
	GroupURL    string   `json:"groupUrl"`
	TargetURL   string   `json:"targetUrl"`
	Status      string   `json:"status"`
	UsedExample bool     `json:"usedExample"`
	PostedAt    string   `json:"postedAt"`
	Estimated   bool     `json:"postedAtIsEstimated"`
}

var postHost = regexp.MustCompile(`^(?:www\.|[a-z]{2}\.)?linkedin\.com$`)
var postPath = regexp.MustCompile(`^/feed/update/urn:li:(activity|ugcPost):([1-9][0-9]{0,24})/?$`)
var groupPostPath = regexp.MustCompile(`^/feed/update/urn:li:groupPost:([1-9][0-9]{0,18})-([1-9][0-9]{0,24})/?$`)
var slugPostPath = regexp.MustCompile(`^/posts/[^/]*[-_]activity-([1-9][0-9]{0,24})-[^/]*/?$`)

func parseApifyRows(rows []apifyRow, target string, group bool, limit int) ([]Post, error) {
	posts := []Post{}
	seen := map[string]bool{}
	emptyVerified := false
	for _, row := range rows {
		if row.UsedExample {
			return nil, fmt.Errorf("Apify returned example data")
		}
		owner := row.CompanyURL
		if group {
			owner = row.GroupURL
			if owner == "" {
				owner = row.TargetURL
			}
		}
		if owner != "" {
			canonical, e := NormalizeURL(owner)
			if e != nil || canonical != target {
				return nil, fmt.Errorf("Apify returned data from a different LinkedIn source")
			}
		}
		switch row.Status {
		case "", "ok", "success", "post", "delivered":
		case "no_data", "skipped_date_window", "skipped.all_repeat":
			if owner == "" {
				return nil, fmt.Errorf("Apify returned an unattributed empty-source status")
			}
			emptyVerified = true
			continue
		case "summary", "run_summary", "completed", "input_note":
			continue
		default:
			return nil, fmt.Errorf("Apify source status %q; inspect the run in Apify Console", row.Status)
		}
		if strings.TrimSpace(row.Text) == "" {
			continue
		}
		if owner == "" {
			return nil, fmt.Errorf("Apify post is missing its source URL")
		}
		rawURL := row.URL
		if rawURL == "" {
			rawURL = row.PostURL
		}
		id, canonical, e := postIdentity(rawURL)
		if e != nil {
			return nil, e
		}
		if group && strings.HasPrefix(id, "group-") {
			groupID := strings.TrimSuffix(strings.TrimPrefix(target, "https://www.linkedin.com/groups/"), "/")
			if !strings.HasPrefix(id, "group-"+groupID+"-") {
				return nil, fmt.Errorf("Apify returned a post from a different group")
			}
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		text := row.Text
		links := append([]string(nil), row.ArticleURLs...)
		if row.ArticleLink != "" {
			links = append(links, row.ArticleLink)
		}
		if len(links) > 5 {
			links = links[:5]
		}
		for _, link := range links {
			u, e := url.Parse(link)
			if e == nil && len(link) <= 2048 && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil {
				text += "\n\nLinked article: " + link
			}
		}
		post := Post{ID: id, URL: canonical, Text: text}
		if row.PostedAt != "" && !row.Estimated {
			if t, e := time.Parse(time.RFC3339Nano, row.PostedAt); e == nil {
				post.PostedAt = &t
			}
		}
		posts = append(posts, post)
		if len(posts) > limit {
			return nil, fmt.Errorf("Apify returned more than the configured post limit")
		}
	}
	if len(posts) == 0 && !emptyVerified {
		return nil, fmt.Errorf("Apify returned no verified readable posts; inspect source access, output format or image-only posts")
	}
	return posts, nil
}

func postIdentity(raw string) (string, string, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawPath != "" {
		return "", "", fmt.Errorf("Apify returned an invalid LinkedIn post URL")
	}
	host := strings.ToLower(u.Hostname())
	if !postHost.MatchString(host) {
		return "", "", fmt.Errorf("Apify returned a non-LinkedIn post URL")
	}
	if m := groupPostPath.FindStringSubmatch(u.Path); m != nil {
		return "group-" + m[1] + "-" + m[2], "https://www.linkedin.com/feed/update/urn:li:groupPost:" + m[1] + "-" + m[2], nil
	}
	if m := postPath.FindStringSubmatch(u.Path); m != nil {
		id := m[2]
		if m[1] == "ugcPost" {
			id = "ugc-" + id
		}
		return id, "https://www.linkedin.com/feed/update/urn:li:" + m[1] + ":" + m[2] + "/", nil
	}
	if m := slugPostPath.FindStringSubmatch(u.Path); m != nil {
		return m[1], "https://www.linkedin.com/feed/update/urn:li:activity:" + m[1] + "/", nil
	}
	return "", "", fmt.Errorf("Apify returned an unrecognized LinkedIn post URL")
}

func (a *Apify) run(ctx context.Context, actor string, input any, charge float64, timeout, memory, maxItems int) (result actorRun, err error) {
	params := url.Values{"timeout": {strconv.Itoa(timeout)}, "memory": {strconv.Itoa(memory)}, "maxTotalChargeUsd": {fmt.Sprintf("%.2f", charge)}, "restartOnError": {"false"}, "waitForFinish": {"1"}, "maxItems": {strconv.Itoa(maxItems)}}
	var response runResponse
	if e := a.request(ctx, http.MethodPost, "/acts/"+actor+"/runs?"+params.Encode(), input, &response); e != nil {
		return actorRun{}, e
	}
	run := response.Data
	if !resourceID.MatchString(run.ID) {
		return actorRun{}, fmt.Errorf("Apify returned an invalid run ID")
	}
	terminal := false
	defer func() {
		if err != nil {
			err = fmt.Errorf("Apify run %s: %w", run.ID, err)
		}
		if !terminal {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = a.request(cleanup, http.MethodPost, "/actor-runs/"+run.ID+"/abort", nil, nil)
		}
	}()
	for {
		switch run.Status {
		case "SUCCEEDED":
			terminal = true
		case "FAILED", "TIMED-OUT", "ABORTED":
			terminal = true
			return actorRun{}, fmt.Errorf("Apify run %s ended with status %s", run.ID, run.Status)
		case "READY", "RUNNING", "TIMING-OUT", "ABORTING":
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return actorRun{}, ctx.Err()
			case <-timer.C:
			}
			if e := a.request(ctx, http.MethodGet, "/actor-runs/"+run.ID+"?waitForFinish=5", nil, &response); e != nil {
				return actorRun{}, e
			}
			if response.Data.ID != run.ID {
				return actorRun{}, fmt.Errorf("Apify returned a different run identity")
			}
			run = response.Data
			continue
		default:
			return actorRun{}, fmt.Errorf("Apify returned an unknown run status")
		}
		break
	}
	if !resourceID.MatchString(run.Dataset) {
		return actorRun{}, fmt.Errorf("Apify run has no valid dataset")
	}
	return run, nil
}

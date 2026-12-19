package linkedinfeed

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

const companyActor = "automatic~linkedin-company-posts-scraper"
const groupActor = "steadyfetch~linkedin-group-posts-scraper"
const apifyURL = "https://api.apify.com/v2"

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

type actorRun = sources.ApifyRun

var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (a *Apify) request(ctx context.Context, method, path string, input any, out any) error {
	return sources.NewApifyTransport(a.client, a.baseURL, a.config.token).Request(ctx, method, path, input, out)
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

func (a *Apify) run(ctx context.Context, actor string, input any, charge float64, timeout, memory, maxItems int) (actorRun, error) {
	return sources.NewApifyTransport(a.client, a.baseURL, a.config.token).Run(ctx, actor, input, charge, timeout, memory, maxItems)
}

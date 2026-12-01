package linkedinfeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/htmltext"
	"golang.org/x/net/html"
)

type Post struct {
	ID, URL, Text string
	PostedAt      *time.Time
}

var activityID = regexp.MustCompile(`^urn:li:activity:([1-9][0-9]{0,24})$`)

// Parse reads bounded public feed cards only. Navigation, recommendations and
// login pages cannot become vacancy descriptions. No cookies or private API.
func Parse(root *html.Node) ([]Post, error) {
	posts := []Post{}
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(posts) >= 20 {
			return
		}
		id := sources.Attr(n, "data-id")
		if id == "" {
			id = sources.Attr(n, "data-entity-urn")
		}
		if m := activityID.FindStringSubmatch(id); m != nil {
			if !seen[m[1]] {
				var content *html.Node
				var find func(*html.Node)
				find = func(c *html.Node) {
					if content != nil {
						return
					}
					if sources.HasClass(c, "attributed-text-segment-list__content") || sources.HasClass(c, "main-feed-activity-card__commentary") {
						content = c
						return
					}
					for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
						find(ch)
					}
				}
				find(n)
				if content != nil {
					var b strings.Builder
					_ = html.Render(&b, content)
					text := strings.TrimSpace(htmltext.ToMarkdown(b.String()))
					if text != "" {
						posts = append(posts, Post{ID: m[1], URL: "https://www.linkedin.com/feed/update/urn:li:activity:" + m[1] + "/", Text: text})
						seen[m[1]] = true
					}
				}
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	if root != nil {
		walk(root)
	}
	if len(posts) == 0 {
		return nil, fmt.Errorf("no readable public posts; LinkedIn may require sign-in or have changed its page format")
	}
	return posts, nil
}

type PostCache interface {
	GetLinkedInFeedPost(context.Context, string) (db.LinkedinFeedPost, error)
	SaveLinkedInFeedPost(context.Context, db.SaveLinkedInFeedPostParams) error
}
type PostFetcher interface {
	FetchPosts(context.Context, string) ([]Post, error)
}

type Collector struct {
	Posts     PostFetcher
	HTTP      sources.HTMLGetter
	Extractor telegram.Extractor
	Cache     PostCache
}

func (c Collector) Fetch(ctx context.Context, raw string) ([]sources.Job, error) {
	target, err := NormalizeURL(raw)
	if err != nil {
		return nil, err
	}
	var posts []Post
	if c.Posts != nil {
		posts, err = c.Posts.FetchPosts(ctx, target)
	} else {
		var root *html.Node
		root, err = c.HTTP.GetHTML(ctx, target)
		if err != nil {
			return nil, fmt.Errorf("LinkedIn public feed unavailable: %w", err)
		}
		posts, err = Parse(root)
	}
	if err != nil {
		return nil, err
	}
	jobs := []sources.Job{}
	for _, post := range posts {
		posted := ""
		if post.PostedAt != nil {
			posted = post.PostedAt.UTC().Format(time.RFC3339Nano)
		}
		sum := sha256.Sum256([]byte(post.Text + "\n" + posted))
		hash := hex.EncodeToString(sum[:])
		cached, err := c.Cache.GetLinkedInFeedPost(ctx, post.URL)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil && cached.ContentHash == hash {
			var saved []sources.Job
			if err = json.Unmarshal(cached.Jobs, &saved); err != nil {
				return nil, err
			}
			jobs = append(jobs, saved...)
			continue
		}
		if c.Extractor == nil {
			return nil, fmt.Errorf("configure LLM_BASE_URL, LLM_API_KEY and LLM_MODEL to extract vacancies from LinkedIn posts")
		}
		ex, err := c.Extractor.Extract(ctx, post.Text, telegram.KindAuthored)
		if err != nil {
			return nil, err
		}
		if err = ex.Validate(); err != nil {
			return nil, err
		}
		extracted := []sources.Job{}
		identities := map[string]bool{}
		for _, j := range ex.Jobs {
			// Title and employer keep identity independent of model output ordering.
			key := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(j.Title)) + "\n" + strings.ToLower(strings.TrimSpace(j.Company))))
			id := "post-" + post.ID + "-" + hex.EncodeToString(key[:8])
			if identities[id] {
				continue
			}
			identities[id] = true
			extracted = append(extracted, sources.Job{ExternalID: id, URL: post.URL, Title: j.Title, Company: j.Company, Location: j.Location, Remote: j.Remote, PostedAt: post.PostedAt, Description: htmltext.Sanitize(j.Description)})
		}
		body, err := json.Marshal(extracted)
		if err != nil {
			return nil, err
		}
		if err = c.Cache.SaveLinkedInFeedPost(ctx, db.SaveLinkedInFeedPostParams{URL: post.URL, ContentHash: hash, Jobs: body}); err != nil {
			return nil, err
		}
		jobs = append(jobs, extracted...)
	}
	return jobs, nil
}

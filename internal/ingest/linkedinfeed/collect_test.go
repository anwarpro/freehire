package linkedinfeed

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
	"golang.org/x/net/html"
)

func TestNormalizeURL(t *testing.T) {
	for _, raw := range []string{"https://www.linkedin.com/company/talent-mesh-tech", "https://www.linkedin.com/company/talent-mesh-tech/posts/?trk=foo#x"} {
		got, err := NormalizeURL(raw)
		if err != nil || got != "https://www.linkedin.com/company/talent-mesh-tech/posts/" {
			t.Fatalf("%q: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"http://www.linkedin.com/groups/1/", "https://linkedin.com.evil.test/company/test/", "https://user@www.linkedin.com/company/test/", "https://www.linkedin.com:443/groups/1/", "https://www.linkedin.com/in/example/", "https://www.linkedin.com/company/../feed/", "https://www.linkedin.com/company/test%2fposts/", "https://www.linkedin.com/groups/0/"} {
		if got, err := NormalizeURL(raw); err == nil {
			t.Errorf("accepted %q => %q", raw, got)
		}
	}
	got, err := NormalizeURL("https://www.linkedin.com/groups/40257012/")
	if err != nil || got != "https://www.linkedin.com/groups/40257012/" {
		t.Fatal(got, err)
	}
}

const feedFixture = `<main><article data-id="urn:li:activity:12345"><div class="main-feed-activity-card__commentary"><p>Hiring Python developers in Dhaka. <a href="https://example.test/apply">Apply here</a></p></div><footer>Recommended jobs</footer></article><article data-id="urn:li:activity:12345"><div class="main-feed-activity-card__commentary">Duplicate</div></article></main>`

func TestPublicFeedParsing(t *testing.T) {
	root, _ := html.Parse(strings.NewReader(feedFixture))
	posts, err := Parse(root)
	if err != nil || len(posts) != 1 || strings.Contains(posts[0].Text, "Recommended") || !strings.Contains(posts[0].Text, "https://example.test/apply") || posts[0].URL != "https://www.linkedin.com/feed/update/urn:li:activity:12345/" {
		t.Fatalf("%+v %v", posts, err)
	}
	for _, body := range []string{"", `<html><h1>Sign in to LinkedIn</h1></html>`, `<article data-id="urn:li:activity:123"><p>Unknown markup</p></article>`} {
		root, _ = html.Parse(strings.NewReader(body))
		if _, err = Parse(root); err == nil {
			t.Errorf("accepted unreadable feed %q", body)
		}
	}
}

type fakeHTML struct {
	body string
	err  error
}

func (f fakeHTML) GetHTML(context.Context, string) (*html.Node, error) {
	if f.err != nil {
		return nil, f.err
	}
	return html.Parse(strings.NewReader(f.body))
}

type fakeCache struct {
	posts map[string]db.LinkedinFeedPost
}

func (f *fakeCache) GetLinkedInFeedPost(_ context.Context, url string) (db.LinkedinFeedPost, error) {
	p, ok := f.posts[url]
	if !ok {
		return p, pgx.ErrNoRows
	}
	return p, nil
}
func (f *fakeCache) SaveLinkedInFeedPost(_ context.Context, p db.SaveLinkedInFeedPostParams) error {
	f.posts[p.URL] = db.LinkedinFeedPost{URL: p.URL, ContentHash: p.ContentHash, Jobs: p.Jobs}
	return nil
}

type fakeExtract struct {
	calls int
	err   error
}

func (f *fakeExtract) Extract(context.Context, string, telegram.Kind) (telegram.Extraction, error) {
	f.calls++
	return telegram.Extraction{Jobs: []telegram.ExtractedJob{{Title: "Python Developer", Company: "Example", Description: `<p>Build APIs</p><script>alert(1)</script>`}}}, f.err
}
func TestCollectionCachesAndRefreshesPostContent(t *testing.T) {
	cache := &fakeCache{posts: map[string]db.LinkedinFeedPost{}}
	extract := &fakeExtract{}
	c := Collector{HTTP: fakeHTML{body: feedFixture}, Cache: cache, Extractor: extract}
	first, err := c.Fetch(context.Background(), "https://www.linkedin.com/company/test/")
	if err != nil || len(first) != 1 {
		t.Fatal(first, err)
	}
	second, err := c.Fetch(context.Background(), "https://www.linkedin.com/company/test/posts/")
	if err != nil || len(second) != 1 || first[0].ExternalID != second[0].ExternalID || extract.calls != 1 {
		t.Fatal(second, extract.calls, err)
	}
	if strings.Contains(first[0].Description, "script") {
		t.Fatal("unsafe description")
	}
	c.HTTP = fakeHTML{body: strings.ReplaceAll(feedFixture, "Hiring Python", "Now hiring Python")}
	third, err := c.Fetch(context.Background(), "https://www.linkedin.com/company/test/")
	if err != nil || extract.calls != 2 || third[0].ExternalID != first[0].ExternalID {
		t.Fatal(third, extract.calls, err)
	}
	c.HTTP = fakeHTML{err: errors.New("403 forbidden")}
	if _, err = c.Fetch(context.Background(), "https://www.linkedin.com/company/test/"); err == nil {
		t.Fatal("refusal succeeded")
	}
	if len(cache.posts) != 1 {
		t.Fatal("failure changed stored posts")
	}
}
func TestCollectionRequiresExtractorAndRejectsFailedExtraction(t *testing.T) {
	c := Collector{HTTP: fakeHTML{body: feedFixture}, Cache: &fakeCache{posts: map[string]db.LinkedinFeedPost{}}}
	if _, err := c.Fetch(context.Background(), "https://www.linkedin.com/groups/123/"); err == nil {
		t.Fatal("missing extractor succeeded")
	}
	c.Extractor = &fakeExtract{err: errors.New("model unavailable")}
	if _, err := c.Fetch(context.Background(), "https://www.linkedin.com/groups/123/"); err == nil {
		t.Fatal("failed extraction succeeded")
	}
}

type fixturePosts struct{ posts []Post }

func (f *fixturePosts) FetchPosts(context.Context, string) ([]Post, error) { return f.posts, nil }
func TestApifyPostsShareExtractionCacheAndExactPublicationDates(t *testing.T) {
	when := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	posts := &fixturePosts{posts: []Post{{ID: "12345", URL: "https://www.linkedin.com/feed/update/urn:li:activity:12345/", Text: "Hiring Python developers", PostedAt: &when}}}
	cache := &fakeCache{posts: map[string]db.LinkedinFeedPost{}}
	extract := &fakeExtract{}
	c := Collector{Posts: posts, Cache: cache, Extractor: extract}
	first, err := c.Fetch(context.Background(), companyTarget)
	if err != nil || len(first) != 1 || first[0].PostedAt == nil || !first[0].PostedAt.Equal(when) {
		t.Fatalf("%+v %v", first, err)
	}
	if _, err = c.Fetch(context.Background(), companyTarget); err != nil || extract.calls != 1 {
		t.Fatal(extract.calls, err)
	}
	edited := when.Add(-time.Hour)
	posts.posts[0].PostedAt = &edited
	refreshed, err := c.Fetch(context.Background(), companyTarget)
	if err != nil || extract.calls != 2 || !refreshed[0].PostedAt.Equal(edited) || refreshed[0].ExternalID != first[0].ExternalID {
		t.Fatalf("%+v %v", refreshed, err)
	}
}

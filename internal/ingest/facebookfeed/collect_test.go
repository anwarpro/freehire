package facebookfeed

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
)

type memoryPosts map[string]db.FacebookGroupPost

func (m memoryPosts) GetFacebookGroupPost(_ context.Context, url string) (db.FacebookGroupPost, error) {
	p, ok := m[url]
	if !ok {
		return p, pgx.ErrNoRows
	}
	return p, nil
}
func (m memoryPosts) StoreFacebookGroupPost(_ context.Context, p db.StoreFacebookGroupPostParams) error {
	old := m[p.URL]
	old.URL = p.URL
	old.TextContent = p.TextContent
	old.Media = p.Media
	old.PostID = p.PostID
	m[p.URL] = old
	return nil
}
func (m memoryPosts) SaveFacebookGroupExtraction(_ context.Context, p db.SaveFacebookGroupExtractionParams) error {
	old := m[p.URL]
	old.ContentHash = p.ContentHash
	old.Jobs = p.Jobs
	m[p.URL] = old
	return nil
}

type fakeExtractor struct {
	calls   int
	fail    bool
	reverse bool
}

func (f *fakeExtractor) Extract(_ context.Context, text string, _ telegram.Kind) (telegram.Extraction, error) {
	f.calls++
	if f.fail {
		return telegram.Extraction{}, errors.New("model unavailable")
	}
	if text == "not hiring" {
		return telegram.Extraction{}, nil
	}
	jobs := []telegram.ExtractedJob{{Title: "React Developer", Company: "Test", Description: "নিয়োগ চলছে\n<script>alert(1)</script>"}, {Title: "Python Developer", Company: "Test", Description: "Hiring Python"}}
	if f.reverse {
		jobs[0], jobs[1] = jobs[1], jobs[0]
	}
	return telegram.Extraction{Jobs: jobs}, nil
}
func TestExtractionCacheEditsAndStableMultiRoleIdentity(t *testing.T) {
	store := memoryPosts{}
	extractor := &fakeExtractor{}
	c := Collector{Store: store, Extractor: extractor}
	ctx := context.Background()
	result := Result{RunID: "run1", Posts: []Post{{ID: "123", URL: target + "posts/123/", Text: "Hiring React and Python", Media: json.RawMessage(`[]`)}}}
	first, err := c.Extract(ctx, 1, result)
	if err != nil || len(first) != 2 {
		t.Fatal(first, err)
	}
	again, err := c.Extract(ctx, 1, result)
	if err != nil || len(again) != 2 || extractor.calls != 1 {
		t.Fatal("cache missed", err)
	}
	if strings.Contains(first[0].Description, "<script>") || !strings.Contains(first[0].Description, "নিয়োগ") {
		t.Fatal("unsafe or lost multilingual description")
	}
	extractor.reverse = true
	result.Posts[0].Text += " updated"
	edited, err := c.Extract(ctx, 1, result)
	if err != nil || extractor.calls != 2 || edited[0].ExternalID != first[1].ExternalID {
		t.Fatal("ordering changed identity", err)
	}
	result.Posts[0].Text = "not hiring"
	none, err := c.Extract(ctx, 1, result)
	if err != nil || len(none) != 0 {
		t.Fatal(none, err)
	}
	_, err = c.Extract(ctx, 1, result)
	if err != nil || extractor.calls != 3 {
		t.Fatal("non-job posts not cached")
	}
}
func TestWholeRawDatasetSurvivesExtractionFailure(t *testing.T) {
	store := memoryPosts{}
	c := Collector{Store: store, Extractor: &fakeExtractor{fail: true}}
	result := Result{RunID: "run1", Posts: []Post{{ID: "1", URL: target + "posts/1/", Text: "Hiring"}, {ID: "2", URL: target + "posts/2/", Text: "Another"}}}
	if _, err := c.Extract(context.Background(), 1, result); err == nil {
		t.Fatal("missing failure")
	}
	if len(store) != 2 || store[result.Posts[0].URL].ContentHash != "" {
		t.Fatal("paid raw data lost or failure cached")
	}
}

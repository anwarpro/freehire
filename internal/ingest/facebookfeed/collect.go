package facebookfeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/db"
)

type PostStore interface {
	GetFacebookGroupPost(context.Context, string) (db.FacebookGroupPost, error)
	StoreFacebookGroupPost(context.Context, db.StoreFacebookGroupPostParams) error
	SaveFacebookGroupExtraction(context.Context, db.SaveFacebookGroupExtractionParams) error
}
type Collector struct {
	Store     PostStore
	Extractor telegram.Extractor
}

// Extract persists the original post before any model call and caches zero-job results too.
func (c Collector) Extract(ctx context.Context, sourceID int64, result Result) ([]sources.Job, error) {
	jobs := []sources.Job{}
	// Persist the whole paid dataset before an extraction failure can interrupt it.
	for _, post := range result.Posts {
		var posted pgtype.Timestamptz
		if post.PostedAt != nil {
			posted = pgtype.Timestamptz{Time: *post.PostedAt, Valid: true}
		}
		media := post.Media
		if len(media) == 0 {
			media = []byte(`[]`)
		}
		if err := c.Store.StoreFacebookGroupPost(ctx, db.StoreFacebookGroupPostParams{URL: post.URL, SourceID: sourceID, PostID: post.ID, TextContent: post.Text, Media: media, PostedAt: posted, LastRunID: result.RunID}); err != nil {
			return jobs, err
		}
	}
	for _, post := range result.Posts {
		cached, err := c.Store.GetFacebookGroupPost(ctx, post.URL)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return jobs, err
		}
		stamp := ""
		if post.PostedAt != nil {
			stamp = post.PostedAt.UTC().Format(time.RFC3339Nano)
		}
		if post.Unreadable {
			continue
		}
		sum := sha256.Sum256([]byte("facebook-v1\n" + post.Text + "\n" + stamp))
		hash := hex.EncodeToString(sum[:])
		if cached.ContentHash == hash {
			var saved []sources.Job
			if err = json.Unmarshal(cached.Jobs, &saved); err != nil {
				return jobs, err
			}
			jobs = append(jobs, saved...)
			continue
		}
		if c.Extractor == nil {
			return jobs, fmt.Errorf("configure the extraction model before collecting Facebook vacancies")
		}
		ex, err := c.Extractor.Extract(ctx, post.Text, telegram.KindAuthored)
		if err != nil {
			return jobs, err
		}
		if err = ex.Validate(); err != nil {
			return jobs, err
		}
		extracted := []sources.Job{}
		seen := map[string]bool{}
		for _, j := range ex.Jobs {
			key := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(j.Title)) + "\n" + strings.ToLower(strings.TrimSpace(j.Company))))
			id := "post-" + post.ID + "-" + hex.EncodeToString(key[:8])
			if seen[id] {
				continue
			}
			seen[id] = true
			extracted = append(extracted, sources.Job{ExternalID: id, URL: post.URL, Title: j.Title, Company: j.Company, Location: j.Location, Remote: j.Remote, PostedAt: post.PostedAt, Description: telegram.TextToHTML(j.Description)})
		}
		body, err := json.Marshal(extracted)
		if err != nil {
			return jobs, err
		}
		if err = c.Store.SaveFacebookGroupExtraction(ctx, db.SaveFacebookGroupExtractionParams{URL: post.URL, ContentHash: hash, Jobs: body}); err != nil {
			return jobs, err
		}
		jobs = append(jobs, extracted...)
	}
	return jobs, nil
}

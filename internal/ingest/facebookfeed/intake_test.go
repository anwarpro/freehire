package facebookfeed

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func testIntakeBatch(now time.Time) IntakeBatch {
	return IntakeBatch{SchemaVersion: 1, ClientBatchID: "muse-20261213-01", Posts: []IntakePost{{SourceID: 1, PostID: "123", URL: "https://m.facebook.com/groups/example/permalink/123/?ref=share", RawText: "We are hiring a Go developer", ObservedAt: now, Visibility: "public"}}}
}
func TestIntakeValidation(t *testing.T) {
	now := time.Now()
	b := testIntakeBatch(now)
	if err := b.Validate(now); err != nil {
		t.Fatal(err)
	}
	if b.Posts[0].URL != "https://www.facebook.com/groups/example/posts/123/" {
		t.Fatal("URL was not canonicalized")
	}
	for name, change := range map[string]func(*IntakeBatch){
		"private":           func(b *IntakeBatch) { b.Posts[0].Visibility = "private" },
		"host":              func(b *IntakeBatch) { b.Posts[0].URL = "https://evil.test/groups/example/posts/123/" },
		"id mismatch":       func(b *IntakeBatch) { b.Posts[0].PostID = "456" },
		"future":            func(b *IntakeBatch) { b.Posts[0].ObservedAt = now.Add(time.Hour) },
		"stale observation": func(b *IntakeBatch) { b.Posts[0].ObservedAt = now.Add(-8 * 24 * time.Hour) },
		"oversized text":    func(b *IntakeBatch) { b.Posts[0].RawText = strings.Repeat("x", 20001) },
		"nul":               func(b *IntakeBatch) { b.Posts[0].RawText = "text\x00" },
		"schema":            func(b *IntakeBatch) { b.SchemaVersion = 2 },
		"empty batch":       func(b *IntakeBatch) { b.Posts = nil },
		"too many posts":    func(b *IntakeBatch) { b.Posts = make([]IntakePost, 21) },
		"batch identifier":  func(b *IntakeBatch) { b.ClientBatchID = "spaces are invalid" },
	} {
		t.Run(name, func(t *testing.T) {
			b := testIntakeBatch(now)
			change(&b)
			if !errors.Is(b.Validate(now), ErrIntakeInvalid) {
				t.Fatal("unsafe input accepted")
			}
		})
	}
}

func TestUnreadablePostRetainedForReview(t *testing.T) {
	b := testIntakeBatch(time.Now())
	b.Posts[0].RawText = ""
	if err := b.Validate(time.Now()); err != nil {
		t.Fatal(err)
	}
}

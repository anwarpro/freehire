//go:build integration

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestSocialIntakeSecurityAndIdempotency(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	q := db.New(pool)
	var admin, user int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,role,email_verified) VALUES('admin@intake.test','admin',true) RETURNING id`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,role,email_verified) VALUES('user@intake.test','user',true) RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	issuer := auth.NewIssuer("intake-test-secret", time.Hour)
	adminCookie, _ := issuer.Issue(admin, testTokenVersion)
	userCookie, _ := issuer.Issue(user, testTokenVersion)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h := newSocialIntakeHandlers(pool, q, teamreview.New(pool, q, authHasher{}))
	h.register(app.Group("/api/v1"), middleware{cookie: auth.RequireAuth(issuer, testVersions)})
	call := func(method, path, key, cookie string, body any) (int, []byte) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequestWithContext(ctx, method, "/api/v1"+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		if cookie != "" {
			r.Header.Set("Cookie", auth.CookieName+"="+cookie)
		}
		res, err := app.Test(r, 15000)
		if err != nil {
			return 0, []byte(err.Error())
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}
	want := func(method, path, key, cookie string, body any, expected int) []byte {
		t.Helper()
		code, raw := call(method, path, key, cookie, body)
		if code != expected {
			t.Fatalf("%s %s status=%d want=%d: %s", method, path, code, expected, raw)
		}
		return raw
	}
	decode := func(raw []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	keyPath := "/team/social-intake-keys"
	intakePath := "/integrations/social-posts"
	keyInput := map[string]any{"name": "Muse test", "source_ids": []int64{1}, "daily_limit": 3, "public_groups_confirmed": true}
	want("POST", keyPath, "", userCookie, keyInput, 403)
	keyInput["public_groups_confirmed"] = false
	want("POST", keyPath, "", adminCookie, keyInput, 400)
	keyInput["public_groups_confirmed"] = true
	var minted struct {
		Data struct {
			ID    int64  `json:"id"`
			Token string `json:"token"`
		}
	}
	decode(want("POST", keyPath, "", adminCookie, keyInput, 201), &minted)
	key := minted.Data.Token
	if !strings.HasPrefix(key, "fhk_") {
		t.Fatal("missing key")
	}
	listed := want("GET", keyPath, "", adminCookie, nil, 200)
	if strings.Contains(string(listed), key) || strings.Contains(string(listed), "token_hash") {
		t.Fatal("secret leaked in key listing")
	}
	want("GET", intakePath+"/sources", "", adminCookie, nil, 401)
	want("GET", intakePath+"/sources", key, "", nil, 200)
	allowed, e := q.ListEnabledFacebookGroupSources(ctx)
	if e != nil || len(allowed) != 0 {
		t.Fatal("external source still scheduled for Apify", e)
	}
	now := time.Now().UTC()
	b := facebookfeed.IntakeBatch{SchemaVersion: 1, ClientBatchID: "batch-one", Posts: []facebookfeed.IntakePost{{SourceID: 1, PostID: "123", URL: "https://www.facebook.com/groups/findwebdeveloperbd/posts/123/", RawText: "We are hiring a Go developer", ObservedAt: now, Visibility: "public"}}}
	var receipt struct{ Data facebookfeed.IntakeReceipt }
	decode(want("POST", intakePath, key, "", b, 202), &receipt)
	if len(receipt.Data.Items) != 1 || receipt.Data.Items[0].Status != "queued" {
		t.Fatal("receipt missing queued item")
	}
	original := receipt.Data.ID
	want("POST", intakePath, key, "", b, 202)
	b.Posts[0].RawText = "Changed"
	want("POST", intakePath, key, "", b, 409)
	b.Posts[0].RawText = "We are hiring a Go developer"
	b.ClientBatchID = "duplicate-batch"
	decode(want("POST", intakePath, key, "", b, 202), &receipt)
	if receipt.Data.Items[0].Status != "duplicate" || receipt.Data.Items[0].DuplicateOf != original {
		t.Fatal("cross-batch duplicate not linked")
	}
	b.ClientBatchID = "forbidden"
	b.Posts[0].SourceID = 99
	want("POST", intakePath, key, "", b, 403)
	b.Posts[0].SourceID = 1
	b.Posts[0].URL = "https://www.facebook.com/groups/other/posts/123/"
	want("POST", intakePath, key, "", b, 403)
	b.Posts[0].URL = "https://www.facebook.com/groups/findwebdeveloperbd/posts/123/"
	b.Posts[0].Visibility = "private"
	want("POST", intakePath, key, "", b, 400)
	b.Posts[0].Visibility = "public"
	// Two concurrent requests compete for one remaining daily slot.
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			copyB := b
			copyB.Posts = append([]facebookfeed.IntakePost(nil), b.Posts...)
			copyB.ClientBatchID = fmt.Sprintf("concurrent-%d", i)
			copyB.Posts[0].PostID = fmt.Sprintf("%d", 200+i)
			copyB.Posts[0].URL = fmt.Sprintf("https://www.facebook.com/groups/findwebdeveloperbd/posts/%d/", 200+i)
			code, _ := call("POST", intakePath, key, "", copyB)
			codes <- code
		})
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[202] != 1 || counts[429] != 1 {
		t.Fatalf("daily budget raced: %v", counts)
	}
	// Full budget still permits an identical idempotent retry.
	b.ClientBatchID = "batch-one"
	want("POST", intakePath, key, "", b, 202)
	var second struct {
		Data struct {
			ID    int64
			Token string
		}
	}
	decode(want("POST", keyPath, "", adminCookie, keyInput, 201), &second)
	want("GET", intakePath+"/batches/"+original, second.Data.Token, "", nil, 404)
	want("DELETE", fmt.Sprintf("%s/%d", keyPath, minted.Data.ID), "", adminCookie, nil, 204)
	want("POST", intakePath, key, "", b, 401)
	if _, err := pool.Exec(ctx, `UPDATE social_ingest_keys SET expires_at=now()-interval '1 second' WHERE id=$1`, second.Data.ID); err != nil {
		t.Fatal(err)
	}
	want("GET", intakePath+"/sources", second.Data.Token, "", nil, 401)
	// Account deletion must revoke owned credentials and remove their queued data.
	if err := q.DeleteUser(ctx, admin); err != nil {
		t.Fatal("intake must not block account deletion", err)
	}
	want("GET", intakePath+"/sources", key, "", nil, 401)
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM social_ingest_keys)+(SELECT count(*) FROM social_ingest_batches)+(SELECT count(*) FROM social_ingest_items)`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal(remaining, err)
	}
}

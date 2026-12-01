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
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestAdminLinkedInSources(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	q := db.New(pool)
	user := func(email, role string, verified bool) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO users(email,role,email_verified) VALUES($1,$2,$3) RETURNING id`, email, role, verified).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	manager := user("manager@team.test", "moderator", true)
	admin := user("admin@team.test", "admin", true)
	ordinary := user("ordinary@team.test", "user", true)
	issuer := auth.NewIssuer("team-test-secret", time.Hour)
	cookie := func(id int64) string {
		token, err := issuer.Issue(id, testTokenVersion)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	newTeamReviewHandlers(pool, q).register(app.Group("/api/v1"), middleware{cookie: auth.RequireAuth(issuer, testVersions)})
	call := func(method, path, token string, input any) (int, []byte) {
		var body []byte
		if input != nil {
			body, _ = json.Marshal(input)
		}
		r := httptest.NewRequest(method, "/api/v1/team"+path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Cookie", auth.CookieName+"="+token)
		}
		res, err := app.Test(r, 10000)
		if err != nil {
			return 0, []byte(err.Error())
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}
	want := func(method, path, token string, input any, expected int) []byte {
		t.Helper()
		code, raw := call(method, path, token, input)
		if code != expected {
			t.Fatalf("%s %s: %d want %d: %s", method, path, code, expected, raw)
		}
		return raw
	}
	modCookie, adminCookie, ordinaryCookie := cookie(manager), cookie(admin), cookie(ordinary)

	if _, err := pool.Exec(ctx, `INSERT INTO team_members(user_id,name) VALUES($1,'Reviewer')`, ordinary); err != nil {
		t.Fatal(err)
	}
	for _, cookie := range []string{ordinaryCookie, cookie(user("nonstaff@linkedin.test", "user", true))} {
		want("GET", "/linkedin-sources", cookie, nil, 403)
		want("POST", "/linkedin-sources", cookie, map[string]any{"name": "Test", "url": "https://www.linkedin.com/company/test/"}, 403)
		want("PATCH", "/linkedin-sources/1", cookie, map[string]any{"name": "Test", "enabled": false, "expected_version": 1}, 403)
	}
	want("GET", "/linkedin-sources", "", nil, 401)
	t.Setenv("APIFY_TOKEN", "admin-test-secret-apify-token")
	initial := want("GET", "/linkedin-sources", adminCookie, nil, 200)
	if !strings.Contains(string(initial), "talent-mesh-tech") || !strings.Contains(string(initial), "40257012") {
		t.Fatal("seed sources missing")
	}
	if strings.Contains(string(initial), "admin-test-secret-apify-token") || !strings.Contains(string(initial), `"provider":"apify"`) {
		t.Fatal("unsafe or missing collection metadata")
	}
	input := map[string]any{"name": "Extra company", "url": "https://www.linkedin.com/company/extra/?trk=shared"}
	raw := want("POST", "/linkedin-sources", adminCookie, input, 201)
	var created struct {
		Data db.LinkedinFeedSource `json:"data"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.URL != "https://www.linkedin.com/company/extra/posts/" {
		t.Fatal(created.Data.URL)
	}
	input["url"] = "https://www.linkedin.com/company/extra/posts/"
	want("POST", "/linkedin-sources", adminCookie, input, 409)
	input["url"] = "https://attacker.test/company/extra/"
	want("POST", "/linkedin-sources", adminCookie, input, 400)
	path := fmt.Sprintf("/linkedin-sources/%d", created.Data.ID)
	change := map[string]any{"name": "Extra company", "enabled": false, "expected_version": 1}
	want("PATCH", path, modCookie, change, 200)
	want("PATCH", path, adminCookie, change, 409)
	enabled, err := q.ListEnabledLinkedInFeedSources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, feed := range enabled {
		if feed.ID == created.Data.ID {
			t.Fatal("paused source selected for collection")
		}
	}
	change["enabled"] = true
	change["expected_version"] = 2
	want("PATCH", path, adminCookie, change, 200)
	if err = q.RecordLinkedInFeedAttempt(ctx, db.RecordLinkedInFeedAttemptParams{ID: created.Data.ID, LastError: "sign-in required"}); err != nil {
		t.Fatal(err)
	}
	status := want("GET", "/linkedin-sources", adminCookie, nil, 200)
	if !strings.Contains(string(status), "sign-in required") {
		t.Fatal("failure missing")
	}
	if err = q.RecordLinkedInFeedAttempt(ctx, db.RecordLinkedInFeedAttemptParams{ID: created.Data.ID, LastJobs: 2}); err != nil {
		t.Fatal(err)
	}
	status = want("GET", "/linkedin-sources", adminCookie, nil, 200)
	if strings.Contains(string(status), "sign-in required") || !strings.Contains(string(status), `"last_jobs":2`) {
		t.Fatal("success did not update status")
	}
}

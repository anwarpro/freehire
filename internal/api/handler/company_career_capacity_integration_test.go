//go:build integration

package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestCareerSourceManagerSupportsBulkRosterAndRetainsBound(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	insert := func(start, end int) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO boards(provider,board,company,status,surface,url) SELECT 'careerpage','https://company-'||n||'.example/careers','Company '||n,'pending','company-career','https://company-'||n||'.example/careers' FROM generate_series($1::integer,$2::integer)n`, start, end)
		if err != nil {
			t.Fatal(err)
		}
	}
	h := newCompanyCareerHandlers(db.New(pool))
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	app.Get("/sources", h.List)
	call := func() int {
		t.Helper()
		res, err := app.Test(httptest.NewRequestWithContext(ctx, "GET", "/sources", nil), 30000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode == 200 {
			var body struct {
				Data []json.RawMessage `json:"data"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if len(body.Data) != 201 {
				t.Fatalf("truncated source roster: %d", len(body.Data))
			}
		}
		return res.StatusCode
	}
	insert(1, 201)
	if code := call(); code != 200 {
		t.Fatal("bulk sources broke the manager", code)
	}
	insert(202, 5001)
	if code := call(); code != 503 {
		t.Fatal("unbounded source response", code)
	}
}

//go:build integration

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/companycareer"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/platform/db"
	"golang.org/x/net/html"
)

type bulkDiscoverySource struct{}

func (bulkDiscoverySource) Provider() string { return "careerpage" }
func (bulkDiscoverySource) Fetch(_ context.Context, e sources.CompanyEntry) ([]sources.Job, error) {
	return []sources.Job{{ExternalID: "engineer", Company: e.Company, Title: "Software Engineer", URL: e.Board + "/engineer", Description: strings.Repeat("Build software applications with Go and PostgreSQL, collaborate with engineers and review code. ", 15), Location: "Dhaka, Bangladesh"}}, nil
}

type bulkDiscoveryPages struct {
	changed func()
	once    sync.Once
}

func (p *bulkDiscoveryPages) GetHTMLResolved(_ context.Context, u string) (*html.Node, string, error) {
	if strings.Contains(u, "stale.example") {
		p.once.Do(p.changed)
	}
	name := ""
	for _, n := range []string{"Acme", "Other", "Stale", "Retry", "Collision", "Only"} {
		if strings.Contains(u, strings.ToLower(n)+".example") {
			name = n
		}
	}
	if name == "Other" {
		name = "Unrelated employer"
	}
	text := "<title>" + name + "</title><a href='/careers'>Careers</a>"
	if strings.HasSuffix(u, "/careers") {
		text = "<title>" + name + " careers</title><a href='/careers/engineer'>Software Engineer</a>"
	}
	doc, err := html.Parse(strings.NewReader(text))
	return doc, u, err
}

func TestBulkDiscoveryDurabilityIdentityAndAtomicOnboarding(t *testing.T) {
	ctx := context.Background()
	pool := startPostgres(t)
	q := db.New(pool)
	var actor int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,role) VALUES('bulk-mod@example.test','moderator') RETURNING id`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	candidates := companycareer.Candidates{Pool: pool, Queries: q}
	csv := "District,Company Name,Website / Profile,Address\n"
	for _, n := range []string{"Acme", "Other", "Stale", "Retry", "Collision", "Only", "Ignored", "Linked"} {
		csv += "Dhaka," + n + ",https://" + strings.ToLower(n) + ".example/,\n"
	}
	if _, err := candidates.Import(ctx, actor, companycareer.CandidateImportInput{Filename: "bulk.csv", CSV: csv}); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"acme", "other", "stale", "retry", "collision", "only", "ignored", "linked"} {
		var id int64
		if err := pool.QueryRow(ctx, `SELECT id FROM company_source_candidates WHERE name_key=$1`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	if _, err := pool.Exec(ctx, `UPDATE company_source_candidates SET status='ignored' WHERE id=$1`, ids["ignored"]); err != nil {
		t.Fatal(err)
	}
	var linked int64
	if err := pool.QueryRow(ctx, `INSERT INTO boards(provider,board,company,status) VALUES('careerpage','https://already.example/careers','Collision','active') RETURNING id`).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE company_source_candidates SET board_id=$1 WHERE id=$2`, linked, ids["linked"]); err != nil {
		t.Fatal(err)
	}
	// A duplicate queue request must not silently upgrade discovery-only to automatic.
	if _, err := q.EnqueueCompanyCareerDiscovery(ctx, db.EnqueueCompanyCareerDiscoveryParams{ActorID: pgtype.Int8{Int64: actor, Valid: true}, CandidateIds: []int64{ids["only"]}, Automatic: false, BatchLimit: 10}); err != nil {
		t.Fatal(err)
	}
	issuer := auth.NewIssuer("bulk-secret", time.Hour)
	cookie, _ := issuer.Issue(actor, testTokenVersion)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h := newCompanyCandidateHandlers(pool, q)
	h.register(app.Group("/api/v1"), middleware{key: auth.RequireAuthOrKey(issuer, testVersions, apiKeys{q}), moderator: auth.RequireRole(q, "moderator")})
	call := func(method, path string, input any) (int, []byte) {
		t.Helper()
		body, _ := json.Marshal(input)
		r := httptest.NewRequestWithContext(ctx, method, "/api/v1/moderation/company-candidates/discovery"+path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", auth.CookieName+"="+cookie)
		res, err := app.Test(r, 30000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}
	if code, raw := call("POST", "", map[string]any{"automatic": true}); code != 202 || !bytes.Contains(raw, []byte(`"queued":5`)) {
		t.Fatalf("queue: %d %s", code, raw)
	}
	if code, raw := call("POST", "", map[string]any{"automatic": true}); code != 202 || !bytes.Contains(raw, []byte(`"queued":0`)) {
		t.Fatalf("repeat queue: %d %s", code, raw)
	}
	if code, _ := call("POST", "", map[string]any{"limit": 5001}); code != 422 {
		t.Fatal("unbounded queue accepted", code)
	}
	if _, err := pool.Exec(ctx, `UPDATE company_career_discoveries SET state='running',attempts=1,lease_until=now()-interval '1 second' WHERE candidate_id=$1`, ids["retry"]); err != nil {
		t.Fatal(err)
	}
	pages := &bulkDiscoveryPages{changed: func() {
		if _, err := pool.Exec(ctx, `UPDATE company_source_candidates SET notes='human change',version=version+1 WHERE id=$1`, ids["stale"]); err != nil {
			t.Error(err)
		}
	}}
	discoverer := &companycareer.Discoverer{HTTP: pages, Service: &companycareer.Service{Registry: map[string]sources.Source{"careerpage": bulkDiscoverySource{}}}}
	if err := candidates.RunDiscovery(ctx, discoverer, 20, 2); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"acme": "enabled", "retry": "enabled", "other": "needs_review", "stale": "stale", "collision": "needs_review", "only": "needs_review"}
	for name, state := range expected {
		var got, reason string
		var attempts int
		if err := pool.QueryRow(ctx, `SELECT state,reason,attempts FROM company_career_discoveries WHERE candidate_id=$1`, ids[name]).Scan(&got, &reason, &attempts); err != nil || got != state {
			t.Fatalf("%s got %s %s want %s: %v", name, got, reason, state, err)
		}
		if name == "retry" && attempts != 2 {
			t.Fatal("expired lease not reclaimed")
		}
		if name == "only" && reason != "verified_ready_for_review" {
			t.Fatal("discovery-only unexpectedly activated", reason)
		}
	}
	var boards, events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM boards`).Scan(&boards); err != nil || boards != 3 {
		t.Fatal("unexpected board count", boards, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_review_events WHERE snapshot->>'action'='automatic_career_onboarding'`).Scan(&events); err != nil || events != 2 {
		t.Fatal("missing atomic audit events", events, err)
	}
	c, err := q.GetCompanySourceCandidate(ctx, ids["stale"])
	if err != nil || c.Notes != "human change" || c.BoardID.Valid {
		t.Fatal("human change overwritten", c, err)
	}
	if err := candidates.RunDiscovery(ctx, discoverer, 20, 2); err != nil {
		t.Fatal(err)
	}
	acme, err := q.GetCompanySourceCandidate(ctx, ids["acme"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE boards SET status='retired' WHERE id=$1`, acme.BoardID.Int64); err != nil {
		t.Fatal(err)
	}
	if code, raw := call("GET", "?state=needs_review", nil); code != 200 || !bytes.Contains(raw, []byte(`"collection_state":"paused"`)) {
		t.Fatalf("paused discovery source hidden/misreported: %d %s", code, raw)
	}
	if code, raw := call("GET", "?state=enabled", nil); code != 200 || !bytes.Contains(raw, []byte(`"verified_and_enabled"`)) {
		t.Fatalf("readback: %d %s", code, raw)
	}
	if code, _ := call("POST", "/"+jsonNumber(ids["acme"])+"/retry", map[string]any{"automatic": true}); code != 409 {
		t.Fatal("enabled source requeued", code)
	}
}
func jsonNumber(id int64) string { b, _ := json.Marshal(id); return string(b) }

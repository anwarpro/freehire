//go:build integration

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/companycareer"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestCompanyCandidateImportReview(t *testing.T) {
	pool := startPostgres(t)
	q := db.New(pool)
	ctx := context.Background()
	var moderator, member int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(email,role) VALUES('candidate-mod@example.test','moderator') RETURNING id`).Scan(&moderator); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users(email) VALUES('candidate-user@example.test') RETURNING id`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	issuer := auth.NewIssuer("candidate-test-secret", time.Hour)
	modCookie, _ := issuer.Issue(moderator, testTokenVersion)
	memberCookie, _ := issuer.Issue(member, testTokenVersion)
	h := newCompanyCandidateHandlers(pool, q)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError, BodyLimit: 8 * 1024 * 1024})
	h.register(app.Group("/api/v1"), middleware{key: auth.RequireAuthOrKey(issuer, testVersions, apiKeys{q}), moderator: auth.RequireRole(q, "moderator")})
	call := func(method, suffix, cookie string, input any) (int, []byte) {
		t.Helper()
		body, _ := json.Marshal(input)
		r := httptest.NewRequestWithContext(ctx, method, "/api/v1/moderation/company-candidates"+suffix, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.Header.Set("Cookie", auth.CookieName+"="+cookie)
		}
		res, err := app.Test(r, 60000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}
	for _, route := range []struct{ method, path string }{{"GET", ""}, {"GET", "/discovery"}, {"POST", "/discovery"}, {"POST", "/discovery/1/retry"}, {"GET", "/imports"}, {"GET", "/references?search=acme"}, {"GET", "/1"}, {"POST", "/imports/preview"}, {"POST", "/imports"}, {"PATCH", "/1"}} {
		for _, account := range []struct {
			cookie string
			code   int
		}{{"", 401}, {memberCookie, 403}} {
			if code, raw := call(route.method, route.path, account.cookie, nil); code != account.code {
				t.Fatalf("permission %s %s: %d %s", route.method, route.path, code, raw)
			}
		}
	}
	input := companycareer.CandidateImportInput{Filename: "Bangladesh.csv", CSV: "\ufeffDistrict,Company Name,Website / Profile,Address\r\nDhaka,Acme,https://acme.test,Original address\r\n"}
	before, err := q.CountExistingCompanyCandidates(ctx, []string{"acme"})
	if err != nil || before != 0 {
		t.Fatal(err)
	}
	if code, raw := call("POST", "/imports/preview", modCookie, input); code != 200 || !bytes.Contains(raw, []byte(`"new_groups":1`)) {
		t.Fatalf("preview: %d %s", code, raw)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_candidates`).Scan(&n); err != nil || n != 0 {
		t.Fatal("preview persisted data", err)
	}
	if code, raw := call("POST", "/imports", modCookie, input); code != 200 {
		t.Fatalf("import: %d %s", code, raw)
	}
	input.Filename = "renamed.csv"
	if code, raw := call("POST", "/imports", modCookie, input); code != 200 || !bytes.Contains(raw, []byte(`"already_imported":true`)) {
		t.Fatalf("repeat: %d %s", code, raw)
	}
	code, raw := call("GET", "", modCookie, nil)
	var page struct {
		Data []db.ListCompanySourceCandidatesRow `json:"data"`
	}
	if err := json.Unmarshal(raw, &page); err != nil || code != 200 || len(page.Data) != 1 || page.Data[0].InputRows != 1 {
		t.Fatalf("list: %d %s %v", code, raw, err)
	}
	id := page.Data[0].ID
	path := fmt.Sprintf("/%d", id)
	if code, raw := call("GET", path, modCookie, nil); code != 200 || !bytes.Contains(raw, []byte(`"Address":"Original address"`)) || !bytes.Contains(raw, []byte(`"filename":"Bangladesh.csv"`)) {
		t.Fatalf("provenance: %d %s", code, raw)
	}
	review := companycareer.CandidateReviewInput{DisplayName: "Acme confirmed display", Status: "reviewed", Notes: "Official identity checked; feed remains unverified", ExpectedVersion: 1}
	if err := pool.QueryRow(ctx, `SELECT id FROM linkedin_feed_sources ORDER BY id LIMIT 1`).Scan(&review.SourceID); err != nil {
		t.Fatal(err)
	}
	review.SourceKind = "linkedin"
	if code, raw := call("PATCH", path, modCookie, review); code != 200 {
		t.Fatalf("review: %d %s", code, raw)
	}
	if code, _ := call("PATCH", path, modCookie, review); code != 409 {
		t.Fatalf("stale review: %d", code)
	}
	review.ExpectedVersion = 2
	review.SourceKind = "board"
	review.SourceID = 99999999
	if code, _ := call("PATCH", path, modCookie, review); code != 404 {
		t.Fatalf("missing reference: %d", code)
	}
	placed := companycareer.CandidateImportInput{Filename: "Placed.csv", CSV: "Company Name,Company Website,Facebook / LinkedIn URL\nACME,https://other-acme.test,https://facebook.com/acme\n"}
	if code, raw := call("POST", "/imports", modCookie, placed); code != 200 || !bytes.Contains(raw, []byte(`"existing_groups":1`)) {
		t.Fatalf("overlap import: %d %s", code, raw)
	}
	row, err := q.GetCompanySourceCandidate(ctx, id)
	if err != nil || row.Status != "needs_research" || row.Version != 3 || row.Notes != review.Notes || !row.LinkedinSourceID.Valid {
		t.Fatalf("new evidence failed to reopen review: %+v %v", row, err)
	}
	if code, raw := call("GET", "", modCookie, nil); code != 200 || !bytes.Contains(raw, []byte(`"website_host_count":2`)) {
		t.Fatalf("domain conflict: %d %s", code, raw)
	}
	bad := placed
	bad.CSV += "bad,columns\n"
	if code, _ := call("POST", "/imports", modCookie, bad); code != 422 {
		t.Fatalf("malformed import: %d", code)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_imports`).Scan(&n); err != nil || n != 2 {
		t.Fatal("invalid/repeat import wrote a batch", err, n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_review_events WHERE candidate_id=$1`, id).Scan(&n); err != nil || n != 3 {
		t.Fatal("audit not atomic", err, n)
	}
	// Existing registries and canonical jobs must remain untouched by every import/review.
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM jobs)+(SELECT count(*) FROM boards)`).Scan(&n); err != nil || n != 0 {
		t.Fatal("candidate work enabled collection or inserted jobs", err, n)
	}
	for _, suffix := range []string{"?status=garbage", "?after=-1", "?after=overflow", "/references?search=x"} {
		if code, _ := call("GET", suffix, modCookie, nil); code != 400 {
			t.Fatalf("invalid filter %s: %d", suffix, code)
		}
	}
	// Two simultaneous imports of the same bytes create one batch, not duplicate provenance.
	concurrent := companycareer.CandidateImportInput{Filename: "concurrent.csv", CSV: "Company Name,Company Website,Facebook / LinkedIn URL\nConcurrency Ltd,https://concurrent.test,\n"}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := h.service.Import(ctx, moderator, concurrent); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_input_rows WHERE original_name='Concurrency Ltd'`).Scan(&n); err != nil || n != 1 {
		t.Fatal("concurrent import duplicated rows", err, n)
	}
	// Exercise keyset pagination across >50 groups and >100 input rows.
	var many strings.Builder
	many.WriteString("Company Name,Company Website,Facebook / LinkedIn URL\n")
	for i := range 55 {
		fmt.Fprintf(&many, "Pagination %d,,\n", i)
	}
	for range 102 {
		many.WriteString("Repeated Evidence,,\n")
	}
	if code, raw := call("POST", "/imports", modCookie, companycareer.CandidateImportInput{Filename: "many.csv", CSV: many.String()}); code != 200 {
		t.Fatalf("large import: %d %s", code, raw)
	}
	if code, raw := call("GET", "?search=Pagination", modCookie, nil); code != 200 || bytes.Contains(raw, []byte(`"next_cursor":0`)) {
		t.Fatalf("pagination: %d %s", code, raw)
	}
	code, raw = call("GET", "?search=Pagination", modCookie, nil)
	var paged struct {
		Data []db.ListCompanySourceCandidatesRow `json:"data"`
		Meta struct {
			Next int64 `json:"next_cursor"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(raw, &paged); err != nil || code != 200 || len(paged.Data) != 50 {
		t.Fatalf("first page: %d %s", code, raw)
	}
	code, raw = call("GET", fmt.Sprintf("?search=Pagination&after=%d", paged.Meta.Next), modCookie, nil)
	if err := json.Unmarshal(raw, &paged); err != nil || code != 200 || len(paged.Data) != 5 || paged.Meta.Next != 0 {
		t.Fatalf("last page: %d %s", code, raw)
	}
	var repeatedID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM company_source_candidates WHERE name_key='repeatedevidence'`).Scan(&repeatedID); err != nil {
		t.Fatal(err)
	}
	code, raw = call("GET", fmt.Sprintf("/%d", repeatedID), modCookie, nil)
	var provenance struct {
		Rows []json.RawMessage `json:"rows"`
		Meta struct {
			Next int64 `json:"next_cursor"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(raw, &provenance); err != nil || code != 200 || len(provenance.Rows) != 100 || provenance.Meta.Next == 0 {
		t.Fatalf("provenance page: %d %s", code, raw)
	}
	code, raw = call("GET", fmt.Sprintf("/%d?after=%d", repeatedID, provenance.Meta.Next), modCookie, nil)
	if err := json.Unmarshal(raw, &provenance); err != nil || code != 200 || len(provenance.Rows) != 2 || provenance.Meta.Next != 0 {
		t.Fatalf("provenance last page: %d %s", code, raw)
	}
	// Optional local corpus acceptance: never copies the supplied lists into git.
	if dir := os.Getenv("COMPANY_SOURCE_CSV_DIR"); dir != "" {
		for _, name := range []string{"Company_List - Bangladesh.csv", "Unique Placed Companies List - Unique Companies.csv"} {
			content, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if code, raw := call("POST", "/imports", modCookie, companycareer.CandidateImportInput{Filename: name, CSV: string(content)}); code != 200 {
				t.Fatalf("original corpus %s: %d %s", name, code, raw)
			}
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM company_source_input_rows r JOIN company_source_imports i ON i.id=r.import_id WHERE i.filename IN ('Company_List - Bangladesh.csv','Unique Placed Companies List - Unique Companies.csv')`).Scan(&n); err != nil || n != 5155 {
			t.Fatal("original corpus lost rows", n, err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(DISTINCT r.candidate_id) FROM company_source_input_rows r JOIN company_source_imports i ON i.id=r.import_id WHERE i.filename IN ('Company_List - Bangladesh.csv','Unique Placed Companies List - Unique Companies.csv')`).Scan(&n); err != nil || n != 3435 {
			t.Fatal("original corpus grouping differs from audit", n, err)
		}
	}
}

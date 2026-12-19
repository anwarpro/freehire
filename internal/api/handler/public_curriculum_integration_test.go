//go:build integration

package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/job/curriculum"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestPublicCurriculumVisibilityAndCounts(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE curriculum_config SET payload='{"tracks":[{"id":"l1","label":"L1","enabled":true},{"id":"python","label":"Python","enabled":true},{"id":"hidden","label":"Internal","enabled":false}]}'::jsonb`)
	add := func(name string) int64 {
		t.Helper()
		var id int64
		err := pool.QueryRow(ctx, `INSERT INTO jobs(source,external_id,url,title,description,public_slug) VALUES('public-curriculum',$1,'https://example.test/'||$1,'Frontend Engineer','JavaScript required.',$1) RETURNING id`, name).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		exec(`DELETE FROM curriculum_outbox WHERE job_id=$1`, id)
		exec(`INSERT INTO curriculum_matches(job_id,mapping_version,input_hash,evidence,suggested_tracks,matcher_version) SELECT $1,version,'hash','{"private_evidence":"secret"}',ARRAY['l1'],$2 FROM curriculum_config`, id, curriculum.MatcherVersion)
		return id
	}
	public := add("curriculum-public")
	private := add("curriculum-private")
	exec(`UPDATE jobs SET is_private=true WHERE id=$1`, private)
	closed := add("curriculum-closed")
	exec(`UPDATE jobs SET closed_at=now() WHERE id=$1`, closed)
	duplicate := add("curriculum-duplicate")
	exec(`UPDATE jobs SET duplicate_of_role=$2 WHERE id=$1`, duplicate, public)
	old := add("curriculum-old-version")
	exec(`UPDATE curriculum_matches SET matcher_version='curriculum-v2' WHERE job_id=$1`, old)
	unversioned := add("curriculum-unversioned")
	exec(`UPDATE curriculum_matches SET matcher_version='' WHERE job_id=$1`, unversioned)
	mapping := add("curriculum-old-mapping")
	exec(`UPDATE curriculum_matches SET mapping_version=0 WHERE job_id=$1`, mapping)
	dirty := add("curriculum-dirty")
	exec(`UPDATE jobs SET description='Django required.' WHERE id=$1`, dirty)
	stale := add("curriculum-stale-review")
	exec(`UPDATE curriculum_matches SET reviewed_tracks=ARRAY['l1'],reviewed_hash='old',reviewed_mapping_version=mapping_version WHERE job_id=$1`, stale)
	empty := add("curriculum-empty-review")
	exec(`UPDATE curriculum_matches SET reviewed_tracks=ARRAY[]::text[],reviewed_hash=input_hash,reviewed_mapping_version=mapping_version WHERE job_id=$1`, empty)
	manual := add("curriculum-reviewed")
	exec(`UPDATE curriculum_matches SET suggested_tracks=ARRAY[]::text[],reviewed_tracks=ARRAY['python'],reviewed_hash=input_hash,reviewed_mapping_version=mapping_version,review_notes='secret reviewer notes' WHERE job_id=$1`, manual)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	(&publicCurriculumHandlers{queries: q}).register(app.Group("/api/v1"), middleware{})
	get := func(path string, status int) []byte {
		t.Helper()
		res, err := app.Test(httptest.NewRequestWithContext(ctx, "GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status {
			t.Fatalf("%s: status %d: %s", path, res.StatusCode, raw)
		}
		if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "private_evidence") {
			t.Fatalf("private data exposed: %s", raw)
		}
		return raw
	}
	var summary struct {
		Data curriculum.PublicSummary `json:"data"`
	}
	if err := json.Unmarshal(get("/api/v1/curriculum/tracks", 200), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Data.Tracks) != 2 || summary.Data.Tracks[0].Count != 1 || summary.Data.Tracks[1].Count != 1 || !summary.Data.Updating {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	for _, tc := range []struct{ track, slug string }{{"l1", "curriculum-public"}, {"python", "curriculum-reviewed"}} {
		var list struct {
			Data []struct {
				Slug string `json:"public_slug"`
			} `json:"data"`
			Meta struct {
				Total int64 `json:"total"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(get("/api/v1/curriculum/tracks/"+tc.track+"/jobs?limit=1&offset=0", 200), &list); err != nil {
			t.Fatal(err)
		}
		if list.Meta.Total != 1 || len(list.Data) != 1 || list.Data[0].Slug != tc.slug {
			t.Fatalf("wrong filter: %+v", list)
		}
		get("/api/v1/curriculum/tracks/"+tc.track+"/jobs?offset=10000", 400)
	}
	get("/api/v1/curriculum/tracks/hidden/jobs", 404)
	get("/api/v1/curriculum/tracks/unknown/jobs", 404)
	// Public reads must recheck visibility even after a summary has been displayed.
	exec(`UPDATE jobs SET is_private=true WHERE id=$1`, public)
	raw := get("/api/v1/curriculum/tracks/l1/jobs", 200)
	if strings.Contains(string(raw), "curriculum-public") || !strings.Contains(string(raw), `"total":0`) {
		t.Fatalf("visibility flip leaked: %s", raw)
	}
}

func TestPublicCurriculumPageTotalsAndEmptyOffsets(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE curriculum_config SET payload='{"tracks":[{"id":"l1","label":"L1","enabled":true},{"id":"empty","label":"Empty","enabled":true}]}'::jsonb`); err != nil {
		t.Fatal(err)
	}
	want := make([]string, 0, 7)
	for i := 0; i < 7; i++ {
		slug := "page-total-" + strconv.Itoa(i)
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO jobs(source,external_id,url,title,description,public_slug) VALUES('curriculum-page',$1,'https://example.test/'||$1,'Engineer','Complete description.',$1) RETURNING id`, slug).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM curriculum_outbox WHERE job_id=$1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO curriculum_matches(job_id,mapping_version,input_hash,evidence,suggested_tracks,matcher_version) SELECT $1,version,'hash','{}',ARRAY['l1'],$2 FROM curriculum_config`, id, curriculum.MatcherVersion); err != nil {
			t.Fatal(err)
		}
		want = append(want, slug)
	}
	slices.Reverse(want)
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	(&publicCurriculumHandlers{queries: db.New(pool)}).register(app.Group("/api/v1"), middleware{})
	var all []string
	for _, tc := range []struct {
		track                  string
		offset, wantLen, total int
	}{{"l1", 0, 3, 7}, {"l1", 3, 3, 7}, {"l1", 6, 1, 7}, {"l1", 9, 0, 7}, {"empty", 0, 0, 0}, {"empty", 9, 0, 0}} {
		path := "/api/v1/curriculum/tracks/" + tc.track + "/jobs?limit=3&offset=" + strconv.Itoa(tc.offset)
		res, err := app.Test(httptest.NewRequestWithContext(ctx, "GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Data []struct {
				Slug string `json:"public_slug"`
			} `json:"data"`
			Meta struct {
				Total int `json:"total"`
			} `json:"meta"`
		}
		decodeErr := json.NewDecoder(res.Body).Decode(&body)
		_ = res.Body.Close()
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if res.StatusCode != 200 || len(body.Data) != tc.wantLen || body.Meta.Total != tc.total {
			t.Fatalf("%s: status=%d body=%+v", path, res.StatusCode, body)
		}
		if tc.track == "l1" {
			for _, j := range body.Data {
				all = append(all, j.Slug)
			}
		}
	}
	if !slices.Equal(all, want) {
		t.Fatalf("paged jobs=%v want=%v", all, want)
	}
}

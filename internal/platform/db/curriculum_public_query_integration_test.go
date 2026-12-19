//go:build integration

package db

import (
	"context"
	"encoding/json"
	"testing"
)

// This is the production failure shape: a small current generation intersects
// many historical labels, and the only two current sparse matches are oldest.
// A backwards primary-key scan cannot fill LIMIT 20 and reads the whole history.
func TestPublicCurriculumSparsePageDoesNotWalkMatchHistory(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO jobs(source,external_id,url,title,description,public_slug)
 SELECT 'curriculum-plan',g::text,'https://example.test/'||g,'Developer',
 repeat('A complete job description. ',80),'curriculum-plan-'||g
 FROM generate_series(1,40000) g`)
	exec(`DELETE FROM curriculum_outbox`)
	exec(`INSERT INTO curriculum_matches(job_id,mapping_version,input_hash,evidence,suggested_tracks,matcher_version)
 SELECT j.id,c.version,'hash','{}',
 CASE WHEN j.external_id::int<=2 OR j.external_id::int%20=0 THEN ARRAY['sparse']
      WHEN j.external_id::int%17=0 THEN ARRAY['common'] ELSE ARRAY['other'] END,
 CASE WHEN j.external_id::int<=2 OR (j.external_id::int%17=0 AND j.external_id::int%20<>0)
      THEN 'fixture-current' ELSE 'fixture-old' END
 FROM jobs j CROSS JOIN curriculum_config c WHERE j.source='curriculum-plan' AND c.singleton`)
	for _, table := range []string{"jobs", "curriculum_matches", "curriculum_config", "curriculum_outbox"} {
		exec("ANALYZE " + table)
	}
	q := New(pool)
	args := ListPublicCurriculumJobsParams{MatcherVersion: "fixture-current", Track: "sparse", PageLimit: 20}
	rows, err := q.ListPublicCurriculumJobs(ctx, args)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Total != 2 || rows[1].Total != 2 || rows[0].Job.ExternalID != "2" || rows[1].Job.ExternalID != "1" {
		t.Fatalf("sparse page/count/order: %+v", rows)
	}
	// EXPLAIN the generated statement, so the test cannot accidentally measure
	// a faster test-only copy while the actual API retains the history scan.
	var raw []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+listPublicCurriculumJobs,
		args.MatcherVersion, args.Track, args.PageOffset, args.PageLimit).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var plan []struct {
		Plan curriculumPlanNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	var matchRows float64
	var visit func(curriculumPlanNode)
	visit = func(n curriculumPlanNode) {
		if n.Relation == "curriculum_matches" {
			matchRows += (n.Rows + n.Removed) * n.Loops
		}
		for _, child := range n.Plans {
			visit(child)
		}
	}
	visit(plan[0].Plan)
	if matchRows >= 4000 {
		t.Fatalf("sparse page walked match history: rows=%v plan=%s", matchRows, raw)
	}
	// A dense track retains its full count even when only a later page is read.
	common, err := q.ListPublicCurriculumJobs(ctx, ListPublicCurriculumJobsParams{MatcherVersion: "fixture-current", Track: "common", PageLimit: 20, PageOffset: 100})
	if err != nil {
		t.Fatal(err)
	}
	var expected int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM generate_series(1,40000) g WHERE g%17=0 AND g%20<>0`).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if len(common) != 20 || common[0].Total != expected {
		t.Fatalf("dense later page count=%+v expected=%d", common, expected)
	}
	for i := 1; i < len(common); i++ {
		if common[i-1].Job.ID <= common[i].Job.ID {
			t.Fatal("unstable descending page")
		}
	}
}

type curriculumPlanNode struct {
	NodeType    string               `json:"Node Type"`
	Index       string               `json:"Index Name"`
	HeapFetches float64              `json:"Heap Fetches"`
	Relation    string               `json:"Relation Name"`
	Rows        float64              `json:"Actual Rows"`
	Removed     float64              `json:"Rows Removed by Filter"`
	Loops       float64              `json:"Actual Loops"`
	Plans       []curriculumPlanNode `json:"Plans"`
}

// A cache miss must not join the entire current generation of empty or
// disabled-only projections just to return a few public counts.
func TestPublicCurriculumSummarySkipsNoncontributingHistory(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE curriculum_config SET payload='{"tracks":[{"id":"visible","label":"Visible","enabled":true},{"id":"zero","label":"Zero","enabled":true},{"id":"hidden","label":"Hidden","enabled":false}]}'::jsonb`)
	exec(`INSERT INTO jobs(source,external_id,url,title,description,public_slug)
 SELECT 'summary-plan',g::text,'https://example.test/'||g,'Developer','Complete description.','summary-plan-'||g FROM generate_series(1,40000) g`)
	exec(`DELETE FROM curriculum_outbox`)
	exec(`INSERT INTO curriculum_matches(job_id,mapping_version,input_hash,evidence,suggested_tracks,matcher_version)
 SELECT j.id,c.version,'hash','{}',CASE WHEN j.external_id::int<=1000 THEN ARRAY['visible','hidden'] WHEN j.external_id::int%20=0 THEN ARRAY['hidden'] ELSE ARRAY[]::text[] END,'fixture-current'
 FROM jobs j CROSS JOIN curriculum_config c WHERE j.source='summary-plan' AND c.singleton`)
	for _, table := range []string{"jobs", "curriculum_matches", "curriculum_config", "curriculum_outbox"} {
		exec("ANALYZE " + table)
	}
	// Completed heap pages should need no body reads for visibility-only joins.
	exec("VACUUM ANALYZE jobs")
	q := New(pool)
	rows, err := q.ListPublicCurriculumCounts(ctx, "fixture-current")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].ID != "visible" || rows[0].Jobs != 1000 || rows[1].ID != "zero" || rows[1].Jobs != 0 {
		t.Fatalf("summary counts/order/disabled filtering: %+v", rows)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+listPublicCurriculumCounts, "fixture-current").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var plan []struct {
		Plan curriculumPlanNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	var scanned float64
	var coveredJobs float64
	var visit func(curriculumPlanNode)
	visit = func(n curriculumPlanNode) {
		if n.Relation == "jobs" {
			if n.NodeType != "Index Only Scan" || n.Index != "jobs_public_curriculum_visibility_idx" || n.HeapFetches != 0 {
				t.Fatalf("visibility lookup read job bodies: %+v", n)
			}
			coveredJobs += n.Rows * n.Loops
		}
		if n.Relation == "curriculum_matches" {
			scanned += (n.Rows + n.Removed) * n.Loops
		}
		for _, child := range n.Plans {
			visit(child)
		}
	}
	visit(plan[0].Plan)
	if coveredJobs != 1000 {
		t.Fatalf("covered visibility rows=%v", coveredJobs)
	}
	if scanned >= 4000 {
		t.Fatalf("summary scanned noncontributing projections: rows=%v plan=%s", scanned, raw)
	}
	exec(`UPDATE curriculum_config SET payload='{"tracks":[{"id":"hidden","label":"Hidden","enabled":false}]}'::jsonb`)
	rows, err = q.ListPublicCurriculumCounts(ctx, "fixture-current")
	if err != nil || len(rows) != 0 {
		t.Fatalf("no enabled tracks: rows=%+v err=%v", rows, err)
	}
}

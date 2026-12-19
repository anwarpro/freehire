//go:build integration

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/ai/plan"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
	"github.com/strelov1/freehire/internal/job/curriculum"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/tmc/langchaingo/llms"
)

type curriculumModel struct {
	mu       sync.Mutex
	fail     bool
	calls    int
	failAt   int
	response string
}

func (m *curriculumModel) Call(context.Context, string, ...llms.CallOption) (string, error) {
	return "", nil
}
func (m *curriculumModel) GenerateContent(_ context.Context, _ []llms.MessageContent, _ ...llms.CallOption) (*llms.ContentResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.fail || (m.failAt > 0 && m.calls == m.failAt) {
		return nil, errors.New("simulated provider outage")
	}
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: m.response}}}, nil
}

func TestAISyllabusWorkflow(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	user := func(email, role string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO users(email,role,email_verified) VALUES($1,$2,true) RETURNING id`, email, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	admin := user("admin@syllabus.test", "admin")
	ordinary := user("ordinary@syllabus.test", "user")
	reviewer := user("reviewer@syllabus.test", "user")
	exec(`INSERT INTO team_members(user_id,name) VALUES($1,'Reviewer')`, reviewer)
	issuer := auth.NewIssuer("syllabus-test-secret", time.Hour)
	cookie := func(id int64) string {
		token, err := issuer.Issue(id, testTokenVersion)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	quote := "Implement JavaScript and React in a complete application project"
	analysis := curriculum.Analysis{Topics: []curriculum.Topic{{Name: "JavaScript", Aliases: []string{"javascript"}, Depth: "applied", Subtopics: []string{"application project"}, Evidence: []string{quote}}, {Name: "React", Aliases: []string{"react", "reactjs"}, Depth: "applied", Evidence: []string{quote}}}}
	raw, _ := json.Marshal(analysis)
	model := &curriculumModel{response: string(raw)}
	h := newTeamReviewHandlers(pool, q)
	h.syllabusLLM = llmBinding{client: llm.NewWithModel(model)}
	entitlement := &fakeEntitlement{tier: plan.TierPro}
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	h.register(app.Group("/api/v1"), middleware{cookie: auth.RequireAuth(issuer, testVersions), paidAI: paidAIGate(entitlement)})
	call := func(method, path string, actor int64, input any, want int) []byte {
		t.Helper()
		body, _ := json.Marshal(input)
		req := httptest.NewRequestWithContext(ctx, method, "/api/v1/team/curriculum"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if actor > 0 {
			req.Header.Set("Cookie", auth.CookieName+"="+cookie(actor))
		}
		res, err := app.Test(req, 10000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s = %d want %d: %s", method, path, res.StatusCode, want, b)
		}
		if res.Header.Get("Cache-Control") != "private, no-store" && actor > 0 {
			t.Fatal("missing private cache boundary")
		}
		return b
	}
	detail := func(raw []byte) teamreview.SyllabusDetail {
		t.Helper()
		var out struct {
			Data teamreview.SyllabusDetail `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out.Data
	}
	settings, _ := h.service.CurriculumSettings(ctx, admin)
	input := teamreview.SyllabusInput{TrackID: "l1", Label: "L1", Cohort: "batch-12", Source: strings.Repeat(quote+"\n", 300)}
	call("GET", "/syllabuses", 0, nil, 401)
	call("POST", "/syllabuses", ordinary, input, 403)
	call("POST", "/syllabuses", reviewer, input, 403)
	draft := detail(call("POST", "/syllabuses", admin, input, 201))
	path := fmt.Sprintf("/syllabuses/%d", draft.ID)
	if draft.Source != "" || draft.Completed != 0 {
		t.Fatal("unexpected creation response")
	}
	duplicate := detail(call("POST", "/syllabuses", admin, input, 201))
	if duplicate.ID != draft.ID {
		t.Fatal("identical draft duplicated")
	}
	call("POST", path+"/publish", admin, teamreview.SyllabusPublishInput{ExpectedVersion: settings.Version, Analysis: analysis}, 400)
	// The paid middleware is real, even for workspace admins.
	entitlement.tier = plan.TierFree
	call("POST", path+"/analyze", admin, nil, 402)
	entitlement.tier = plan.TierPro
	model.mu.Lock()
	model.failAt = 2
	model.mu.Unlock()
	call("POST", path+"/analyze", admin, nil, 202)
	waitStatus := func(want string) teamreview.SyllabusDetail {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			value, err := h.service.Syllabus(ctx, admin, draft.ID)
			if err != nil {
				t.Fatal(err)
			}
			if value.Status == want {
				return value
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("draft did not reach %s", want)
		return teamreview.SyllabusDetail{}
	}
	failed := waitStatus("failed")
	if failed.Completed != 1 || strings.Contains(failed.Error, "provider") {
		t.Fatal("failed step leaked error or advanced progress")
	}
	model.mu.Lock()
	model.failAt = 0
	model.mu.Unlock()
	// A retry after losing the request/tab completes in the background.
	call("POST", path+"/analyze", admin, nil, 202)
	ready := waitStatus("ready")
	if ready.Completed != ready.Total || len(ready.Analysis.Topics) != 2 {
		t.Fatal("analysis incomplete")
	}
	if got := detail(call("GET", path, admin, nil, 200)); got.Source != "" {
		t.Fatal("progress polling duplicated source")
	}
	if got := detail(call("GET", path+"?include_source=true", admin, nil, 200)); got.Source != input.Source {
		t.Fatal("source not retained")
	}
	// Stale saves and unsupported citations must not publish.
	call("POST", path+"/publish", admin, teamreview.SyllabusPublishInput{ExpectedVersion: settings.Version - 1, Analysis: analysis}, 409)
	invalid := curriculum.Analysis{Topics: []curriculum.Topic{{Name: "Python", Aliases: []string{"python"}, Depth: "applied", Evidence: []string{"An invented Python project"}}}}
	call("POST", path+"/publish", admin, teamreview.SyllabusPublishInput{ExpectedVersion: settings.Version, Analysis: invalid}, 400)
	call("POST", path+"/publish", admin, teamreview.SyllabusPublishInput{ExpectedVersion: settings.Version, Analysis: analysis}, 200)
	published, _ := h.service.CurriculumSettings(ctx, admin)
	if published.Version != settings.Version+1 || published.Progress.Complete {
		t.Fatal("publication did not queue revision rebuild")
	}
	found := false
	for _, tr := range published.Config.Tracks {
		if tr.ID == "l1" {
			found = tr.Profile != nil && tr.Profile.Cohort == "batch-12" && tr.Profile.SyllabusID == draft.ID
		}
	}
	if !found {
		t.Fatal("profile not attached to stable track")
	}
	// Verify the actual projection path, including preserved human decisions.
	var jobID int64
	if err := pool.QueryRow(ctx, `INSERT INTO jobs(source,external_id,title,company,url,description,public_slug) VALUES('careerpage','syllabus-1','Web developer','Example','https://example.test/job','JavaScript and React required','syllabus-job') RETURNING id`).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	tx, _ := pool.Begin(ctx)
	match, err := curriculum.Refresh(ctx, tx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(match.SuggestedTracks, ","), "l1") {
		t.Fatalf("missing automatic label: %+v", match)
	}
	exec(`UPDATE curriculum_matches SET reviewed_tracks='{}',reviewed_hash=input_hash,reviewed_mapping_version=mapping_version WHERE job_id=$1`, jobID)
	exec(`UPDATE jobs SET description='Python required' WHERE id=$1`, jobID)
	tx, _ = pool.Begin(ctx)
	match, err = curriculum.Refresh(ctx, tx, jobID)
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	if match.ReviewedTracks == nil || len(match.ReviewedTracks) != 0 || match.ReviewedHash.String == match.InputHash {
		t.Fatal("human no-fit override lost or not marked stale")
	}
	// Cached work is reusable at the daily draft ceiling.
	exec(`UPDATE curriculum_syllabuses SET created_by=$1`, admin)
	for i := 0; i < 3; i++ {
		in := input
		in.Cohort = fmt.Sprint(i)
		call("POST", "/syllabuses", admin, in, 201)
	}
	if detail(call("POST", "/syllabuses", admin, input, 201)).ID != draft.ID {
		t.Fatal("cached draft refused at daily limit")
	}
	newInput := input
	newInput.Cohort = "over-budget"
	call("POST", "/syllabuses", admin, newInput, 400)
	// Access is checked live on every read, not just when a draft was created.
	exec(`UPDATE users SET role='user' WHERE id=$1`, admin)
	call("GET", path, admin, nil, 403)
	call("POST", path+"/publish", admin, nil, 403)
}

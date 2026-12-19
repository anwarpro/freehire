package curriculum

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/tmc/langchaingo/llms"
)

func TestCompleteCourseExportStructure(t *testing.T) {
	var milestones []any
	moduleNumber := 0
	for milestone := 0; milestone < 15; milestone++ {
		count := 6
		if milestone == 14 {
			count = 13
		}
		var modules []any
		for m := 0; m < count; m++ {
			units := 9
			if moduleNumber == 96 {
				units = 16
			}
			var lessons []any
			for u := 0; u < units; u++ {
				lessons = append(lessons, map[string]any{"name": fmt.Sprintf("Lesson %d: example exercise", u), "contentId": map[string]any{"videoId": "private-video-metadata"}})
			}
			modules = append(modules, map[string]any{"name": fmt.Sprintf("Module %d", moduleNumber), "unit": lessons})
			moduleNumber++
		}
		milestones = append(milestones, map[string]any{"title": fmt.Sprintf("Milestone %d", milestone), "module": modules})
	}
	raw, err := json.Marshal(map[string]any{"data": []any{map[string]any{"title": "Example curriculum", "courseId": "DEMO", "batch": "batch-a", "milestone": milestones, "whatYouWillLearn": []string{"Marketing-only Python promise"}}}})
	if err != nil {
		t.Fatal(err)
	}
	text, chunks, err := NormalizeSyllabus(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chunks, "") != text || !strings.Contains(chunks[len(chunks)-1], "Module 96") {
		t.Fatal("lost the final course section")
	}
	if strings.Contains(text, "videoId") || strings.Contains(text, "Marketing-only") || !strings.Contains(text, "DEMO | batch-a") || strings.Count(text, " > ") != 880 {
		t.Fatal("course structure was not preserved")
	}
	if len(chunks) < 2 || len(chunks) > MaxChunks {
		t.Fatalf("unexpected chunks: %d", len(chunks))
	}
	t.Logf("anonymized export structure: %d bytes, %d sections, 880 units retained", len(text), len(chunks))
	for _, s := range []string{"{bad json", strings.Repeat("x", MaxSourceBytes+1), "short", strings.Repeat("x", chunkRunes*MaxChunks+1)} {
		if _, _, err := NormalizeSyllabus(s); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
func TestCitationsDepthAndMerge(t *testing.T) {
	topic := Topic{Name: "React", Aliases: []string{"react"}, Depth: "practiced", Subtopics: []string{"components"}, Evidence: []string{"React components exercises"}}
	a := Analysis{Topics: []Topic{topic}}
	if err := ValidateAnalysis(a, "Module: React components exercises"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Topic{{Name: "React", Aliases: []string{"react"}, Depth: "expert", Evidence: topic.Evidence}, {Name: "React", Aliases: []string{"react"}, Depth: "applied", Evidence: []string{"This excerpt is invented"}}} {
		if ValidateAnalysis(Analysis{Topics: []Topic{bad}}, "React components exercises") == nil {
			t.Fatal("unsupported assertion accepted")
		}
	}
	second := topic
	second.Depth = "applied"
	second.Evidence = []string{"Build a React application project"}
	second.Subtopics = []string{"routing"}
	merged := MergeSections([]Analysis{a, {Topics: []Topic{second}}})
	if len(merged.Topics) != 1 || merged.Topics[0].Depth != "applied" || len(merged.Topics[0].Evidence) != 2 || len(merged.Topics[0].Subtopics) != 2 {
		t.Fatalf("merge lost source detail: %+v", merged)
	}
}

type syllabusModel struct {
	response string
	max      int
}

func (m *syllabusModel) Call(context.Context, string, ...llms.CallOption) (string, error) {
	return "", nil
}
func (m *syllabusModel) GenerateContent(_ context.Context, _ []llms.MessageContent, opts ...llms.CallOption) (*llms.ContentResponse, error) {
	var co llms.CallOptions
	for _, opt := range opts {
		opt(&co)
	}
	m.max = co.MaxTokens
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: m.response}}}, nil
}
func TestAnalysisUsesSchemaAndBoundedOutput(t *testing.T) {
	a := Analysis{Topics: []Topic{{Name: "React", Aliases: []string{"react"}, Depth: "practiced", Evidence: []string{"React components exercises"}}}}
	raw, _ := json.Marshal(a)
	model := &syllabusModel{response: string(raw)}
	result, err := AnalyzeSection(context.Background(), llm.NewWithModel(model), "React components exercises")
	if err != nil || len(result.Topics) != 1 || model.max != 10000 {
		t.Fatalf("analysis/budget: %+v %v %d", result, err, model.max)
	}
	model.response = `{"topics":[{"name":"Python","aliases":["python"],"depth":"applied","evidence":["Imaginary Python project"]}]}`
	if _, err = AnalyzeSection(context.Background(), llm.NewWithModel(model), "React components exercises"); err == nil {
		t.Fatal("model hallucination accepted")
	}
}
func profileEngine(t *testing.T) *Engine {
	t.Helper()
	var topics []Topic
	for _, skill := range []string{"JavaScript", "React", "Node.js", "MongoDB"} {
		topics = append(topics, Topic{Name: skill, Aliases: []string{strings.ToLower(skill)}, Depth: "applied", Evidence: []string{"Implemented " + skill + " in a course project"}})
	}
	e, err := New(Config{Tracks: []Track{{ID: "l1", Label: "L1", Enabled: true, Minimum: 1, Skills: []Skill{{Name: "React", Aliases: []string{"react"}}}, Profile: &Profile{SyllabusID: 1, Cohort: "batch-12", Policy: "coverage-v1", Topics: topics}}}})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func TestCurriculumCoveragePolicySample(t *testing.T) {
	e := profileEngine(t)
	cases := []struct {
		name, body string
		automatic  bool
	}{
		{"frontend", "JavaScript and React required", true},
		{"backend", "Node.js and MongoDB required", true},
		{"fullstack", "JavaScript, React, Node.js and MongoDB required", true},
		{"single incidental", "We sometimes discuss React", false},
		{"single requirement", "React required", false},
		{"missing language", "Python and Django required", false},
		{"missing database", "React and PostgreSQL required", false},
		{"optional only", "React and JavaScript preferred", false},
		{"alternative", "JavaScript required. React or Vue required", true},
		{"mixed alternatives", "React or Vue and PostgreSQL required", false},
		{"unknown requirements", "Required: ability to design quantum dashboards", false},
		{"advanced", "Advanced JavaScript and React required", false},
		{"negation", "React is not required. JavaScript required", false},
		{"no evidence", "Customer service, shift work and phone support", false},
		{"senior constraints", "JavaScript and React required. Minimum 5 years experience", true},
		{"title only", "", false},
		{"preferred database", "JavaScript and React required. PostgreSQL preferred", true},
		{"unsupported expertise", "Deep understanding of Node.js and MongoDB required", false},
		{"unknown extra", "JavaScript and React required. Required: understand proprietary workflows", false},
		{"synonyms", "Javascript and ReactJS required", true},
		{"unknown conjunct", "JavaScript and React and QuantumDB required", false},
		{"optional experience wording", "<h3>Requirements</h3><p>JavaScript and React</p><h3>Nice to have</h3><p>Experience with Python and Django</p>", true},
		{"explicit mandatory after preferred", "<h3>Requirements</h3><p>JavaScript and React</p><h3>Nice to have</h3><p>Python is required</p>", false},
		{"looking for heading", "<h3>What we're looking for</h3><p>JavaScript and React</p>", true},
		{"heading list", "<h3>Requirements</h3><ul><li>JavaScript</li><li>React</li></ul>", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := e.Match("Web developer", tc.body)
			if (len(out.TrackIDs()) > 0) != tc.automatic {
				t.Fatalf("automatic=%v want=%v: %+v", out.TrackIDs(), tc.automatic, out.Matches[0].Assessment)
			}
			if out.Matches[0].Assessment.SyllabusID != 1 {
				t.Fatal("lost curriculum version")
			}
		})
	}
}

// The real export is an opt-in local check so private course data is not committed.
func TestPrivateSuppliedCurriculumExport(t *testing.T) {
	path := os.Getenv("CURRICULUM_SOURCE_FILE")
	if path == "" {
		t.Skip("private course export is only available in the task workspace")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text, chunks, err := NormalizeSyllabus(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chunks, "") != text || !strings.Contains(text, "Module 81: Assignment 13") || strings.Count(text, " > ") != 880 {
		t.Fatal("private export lost instructional sections")
	}
	t.Logf("private export: %d source bytes; %d normalized bytes; %d complete sections; 880 units", len(raw), len(text), len(chunks))
}

func TestLaterMandatoryDepthCannotBeHidden(t *testing.T) {
	e := profileEngine(t)
	result := e.Match("Developer", "JavaScript and React required. Advanced JavaScript required.")
	if len(result.TrackIDs()) > 0 {
		t.Fatal("later advanced requirement was ignored")
	}
	result = e.Match("Developer", "JavaScript and React required. Reactive systems required.")
	if len(result.TrackIDs()) > 0 {
		t.Fatal("alias substring supplied false coverage")
	}
}
func TestCanonicalSkillMergeAndConciseProjection(t *testing.T) {
	first := Topic{Name: "Node.js", Aliases: []string{"nodejs", "NodeJS"}, Depth: "practiced", Evidence: []string{"Node.js exercises"}}
	second := Topic{Name: "NodeJS", Aliases: []string{"node.js"}, Depth: "applied", Evidence: []string{"NodeJS project implementation"}}
	got := MergeSections([]Analysis{{Topics: []Topic{first}}, {Topics: []Topic{second}}})
	if len(got.Topics) != 1 || got.Topics[0].Depth != "applied" || len(got.Topics[0].Aliases) != 2 {
		t.Fatalf("canonical duplicate not merged: %+v", got)
	}
	topic := got.Topics[0]
	topic.Evidence = append(topic.Evidence, "Additional excerpt")
	topic.Subtopics = []string{"a", "b", "c", "d", "e", "f", "g"}
	small := boundedTopic(&topic)
	if len(small.Evidence) != 2 || len(small.Subtopics) != 6 || len(topic.Evidence) != 3 {
		t.Fatal("projection bounds changed the full profile")
	}
}

func TestCurriculumExtractionDisablesUnnecessaryReasoning(t *testing.T) {
	var effort string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		effort, _ = request["reasoning_effort"].(string)
		content := `{"topics":[{"name":"React","aliases":["react"],"subtopics":[],"depth":"practiced","evidence":["React components exercises"]}]}`
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fixture", "object": "chat.completion", "choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": content}}}})
	}))
	defer server.Close()
	client, err := llm.New(server.URL+"/v1", "fixture-key", "fixture-model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = AnalyzeSection(context.Background(), client, "React components exercises"); err != nil {
		t.Fatal(err)
	}
	if effort != "none" {
		t.Fatalf("extraction reasoning effort=%q", effort)
	}
}

func TestNormalizeRepeatedModelSkillsWithoutInventingEvidence(t *testing.T) {
	a := Analysis{Topics: []Topic{{Name: " React ", Depth: "practiced", Evidence: []string{"React components exercises"}}, {Name: "ReactJS", Aliases: []string{"reactjs", "ReactJS"}, Depth: "applied", Evidence: []string{"Build a React application project"}}}}
	got := normalizeAnalysis(a)
	if len(got.Topics) != 1 || len(got.Topics[0].Aliases) != 2 || got.Topics[0].Depth != "applied" {
		t.Fatalf("normalization=%+v", got)
	}
	if err := ValidateAnalysis(got, "React components exercises. Build a React application project"); err != nil {
		t.Fatal(err)
	}
	got.Topics[0].Evidence = []string{"A made-up course reference"}
	if ValidateAnalysis(got, "React components exercises") == nil {
		t.Fatal("normalization bypassed source evidence")
	}
}

func TestProfileLiteralAliasWithComma(t *testing.T) {
	source := "Search, sorting and pagination exercises"
	got := normalizeAnalysis(Analysis{Topics: []Topic{{Name: "Search, sorting and pagination", Depth: "practiced", Evidence: []string{source}}}})
	if err := ValidateAnalysis(got, source); err != nil {
		t.Fatal(err)
	}
	track := Track{ID: "l1", Label: "L1", Enabled: true, Minimum: 1, Skills: []Skill{{Name: got.Topics[0].Name, Aliases: got.Topics[0].Aliases}}, Profile: &Profile{SyllabusID: 1, Policy: "coverage-v1", Topics: got.Topics}}
	engine, err := New(Config{Tracks: []Track{track}})
	if err != nil {
		t.Fatal(err)
	}
	if len(engine.Match("Developer", "Required: Search, sorting and pagination").Matches) != 1 {
		t.Fatal("literal profile alias did not match")
	}
	track.Profile = nil
	if _, err = New(Config{Tracks: []Track{track}}); err == nil {
		t.Fatal("legacy comma separator validation changed")
	}
	got.Topics[0].Evidence = []string{"Unsupported curriculum reference"}
	if ValidateAnalysis(got, source) == nil {
		t.Fatal("literal alias bypassed source validation")
	}
}

func TestPlainPostingAndTechnologyExperienceRequirements(t *testing.T) {
	e := profileEngine(t)
	good := e.Match("Developer", "✅ Required Skills\nJavaScript\nReact\nMinimum 2 years experience")
	if len(good.TrackIDs()) == 0 {
		t.Fatalf("lost plain-text requirements: %+v", good.Matches[0].Assessment)
	}
	for _, body := range []string{
		"Requirements\nJavaScript and React\n2 years minimum experience installing Drupal systems\n3+ years Linux experience",
		"<ul><li>2 years minimum experience with JavaScript and React</li><li>2 years minimum experience installing, theming, customizing Drupal systems</li><li>3+ years Linux experience</li></ul>",
	} {
		r := e.Match("Developer", body)
		if len(r.TrackIDs()) != 0 {
			t.Fatalf("technology experience disappeared: %+v", r.Matches[0].Assessment)
		}
	}
}

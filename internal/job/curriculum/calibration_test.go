package curriculum

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestCalibratedTechnicalCoverageRemainsStrict(t *testing.T) {
	cases := []struct {
		name, body string
		automatic  bool
	}{
		{"soft skills separate", "Requirements\nJavaScript and React\nClear communication\nTeam player with strong problem-solving and analytical skills", true},
		{"mixed mandatory preferred", "JavaScript and React required. Rust required, Python preferred", false},
		{"unicode unknown soft", "JavaScript and React required. Clear communication সঙ্গে ডেটাবেইজ required", false},
		{"unicode unknown experience", "JavaScript and React required. 2 years ডেটাবেইজ experience required", false},
		{"mixed soft and unknown", "JavaScript and React required. Strong communication and QuantumDB required", false},
		{"language separate", "Requirements\nJavaScript and React\nEnglish: upper-intermediate (speak/read/write)", true},
		{"language with technology", "JavaScript and React required. English and Python required", false},
		{"three alternatives", "JavaScript required. React, Vue or Angular required", true},
		{"explicit group", "Required: (JavaScript or TypeScript) and React", true},
		{"comma group", "JavaScript or TypeScript, and React required", true},
		{"ambiguous stack slash", "JavaScript required. React/Node.js required", false},
		{"language slash", "JavaScript/TypeScript and React required", true},
		{"missing alternative operand", "JavaScript required. React or required", false},
		{"double alternative operator", "JavaScript required. React or or Vue required", false},
		{"unsupported compound disjunction", "(JavaScript and React) or (Node.js and MongoDB) required", false},
		{"ambiguous mixture", "JavaScript or TypeScript and React required", false},
		{"missing conjunct", "(JavaScript or TypeScript) and PostgreSQL required", false},
		{"unknown conjunct", "(JavaScript or TypeScript) and QuantumDB required", false},
		{"unknown alternative conservative", "JavaScript required. React or QuantumUI required", false},
		{"repeated supported alternative", "React or Vue required. React or Angular required", false},
		{"advanced group", "Expert (JavaScript or TypeScript) and React required", false},
		{"negated conjunction", "JavaScript and React are not required", false},
		{"mixed positive and negative", "JavaScript required and React is not required", false},
		{"partial negation", "JavaScript required. React is not required", false},
		{"mixed degree unknown tech", "JavaScript and React required. Bachelor degree with QuantumDB required", false},
		{"technical experience retained", "JavaScript and React required. 2 years minimum experience installing Drupal systems", false},
		{"portfolio supplementary", "A person must have knowledge of JavaScript and React, as well as the availability of term papers or projects that were developed at home for training purposes.", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := profileEngine(t).Match("Developer", tc.body)
			if (len(r.TrackIDs()) > 0) != tc.automatic {
				t.Fatalf("want automatic=%v: %+v", tc.automatic, r.Matches[0].Assessment)
			}
		})
	}
	r := profileEngine(t).Match("Developer", "Requirements\nJavaScript and React\nClear communication\nEnglish: upper-intermediate")
	a := r.Matches[0].Assessment
	if len(a.SoftSkills) != 1 || len(a.Constraints) != 1 || len(a.Unresolved) != 0 {
		t.Fatalf("lost separate evidence: %+v", a)
	}
}

func TestAPIAliasesRequireSourceAndOperationScope(t *testing.T) {
	for _, restEvidence := range []bool{false, true} {
		source := "Fetch JSON data using a web API in an implemented project"
		if restEvidence {
			source = "Fetch JSON data using a REST API in an implemented project"
		}
		topic := Topic{Name: "Web API integration", Aliases: []string{"Fetch API"}, Depth: "applied", Evidence: []string{source}}
		p := profileEngine(t).tracks[0].track
		p.Profile.Topics = append(p.Profile.Topics, topic)
		e, err := New(Config{Tracks: []Track{p}})
		if err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			body string
			want bool
		}{
			{"React required. Integrate API responses required", true},
			{"React required. Integrate RESTful APIs required", restEvidence},
			{"React required. Design REST APIs required", false},
			{"React required. API expertise required", false},
			{"React required. Integrate GraphQL APIs required", false},
			{"React required. Advanced REST API integration required", false},
		}
		for _, tc := range cases {
			r := e.Match("Developer", tc.body)
			if (len(r.TrackIDs()) > 0) != tc.want {
				t.Fatalf("rest evidence=%v body=%s want=%v: %+v", restEvidence, tc.body, tc.want, r.Matches[0].Assessment)
			}
		}
	}
	p := profileEngine(t).tracks[0].track
	p.Profile.Topics = append(p.Profile.Topics, Topic{Name: "API testing", Aliases: []string{"API testing"}, Depth: "applied", Evidence: []string{"Run all API tests in an exercise"}})
	e, err := New(Config{Tracks: []Track{p}})
	if err != nil {
		t.Fatal(err)
	}
	r := e.Match("Developer", "React required. Consume REST APIs required")
	if len(r.TrackIDs()) > 0 {
		t.Fatal("testing falsely established integration")
	}
	foundScope := false
	for _, item := range r.Matches[0].Assessment.Items {
		if item.Skill == "rest" && item.Reason != "" {
			foundScope = true
		}
	}
	if !foundScope {
		t.Fatal("missing API citation/scope explanation")
	}
}

func TestIntroductionAndUnsupportedSpecificsRemainGaps(t *testing.T) {
	e := profileEngine(t)
	// Build a fresh engine so its compiled topics use the modified depth.
	p := e.tracks[0].track
	for i := range p.Profile.Topics {
		if p.Profile.Topics[i].Name == "React" {
			p.Profile.Topics[i].Depth = "introduction"
		}
	}
	e, err := New(Config{Tracks: []Track{p}})
	if err != nil {
		t.Fatal(err)
	}
	r := e.Match("Developer", "JavaScript and React required. Excellent communication skills")
	if len(r.TrackIDs()) > 0 {
		t.Fatal("soft-skill separation promoted introductory teaching")
	}
	found := false
	for _, item := range r.Matches[0].Assessment.Items {
		if strings.Contains(item.Skill, "react") && item.DepthGap {
			found = true
		}
	}
	if !found {
		t.Fatal("missing explicit depth gap")
	}
}

func TestCalibrationPreservesAnalysisCacheIdentity(t *testing.T) {
	sum := sha256.Sum256([]byte("curriculum-v2\x00L1\x00Original syllabus"))
	source := SourceHash("L1", "Original syllabus")
	if source != hex.EncodeToString(sum[:]) {
		t.Fatal("analysis cache identity changed")
	}
	if source == Hash("L1", "Original syllabus") {
		t.Fatal("matching fingerprint still coupled to analysis cache")
	}
}

func TestAPICoverageDoesNotMutatePublishedProfile(t *testing.T) {
	subtopics := make([]string, 1, 2)
	subtopics[0] = "Consuming REST APIs"
	backing := subtopics[:2]
	backing[1] = "unchanged"
	p := profileEngine(t).tracks[0].track
	p.Profile.Topics = append(p.Profile.Topics, Topic{Name: "Web API integration", Aliases: []string{"Fetch API"}, Depth: "applied", Subtopics: subtopics, Evidence: []string{"Fetch JSON data with a REST API"}})
	e, err := New(Config{Tracks: []Track{p}})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Match("Developer", "React required. Integrate REST APIs required").TrackIDs()) == 0 {
		t.Fatal("missing scoped API coverage")
	}
	if backing[1] != "unchanged" {
		t.Fatal("matcher mutated the shared published profile")
	}
}

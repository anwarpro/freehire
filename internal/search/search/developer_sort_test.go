package search

import (
	"encoding/json"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
)

func TestDeveloperRolePriority(t *testing.T) {
	cases := []struct {
		title, category string
		skills          []string
		want            int
	}{
		{"Frontend Developer", "frontend", nil, 0},
		{"Back-end Developer", "backend", nil, 0},
		{"Full Stack Engineer", "fullstack", nil, 0},
		{"Front End Developer", "", nil, 0},
		{"Backend Developer", "", nil, 0},
		{"MERN Stack Developer", "", nil, 0},
		{"MERN Engineer", "software_engineering", nil, 0},
		{"Next.js Developer", "", nil, 0},
		{"NextJS Engineer", "software_engineering", nil, 0},
		{"React Developer", "", nil, 0},
		{"React.js Developer", "", nil, 0},
		{"ReactJS Engineer", "software_engineering", nil, 0},
		{"Node.js Developer", "", nil, 0},
		{"NodeJS Engineer", "software_engineering", nil, 0},
		{"TypeScript Developer", "", nil, 0},
		{"Python Developer", "", nil, 0},
		{"Senior Python Engineer", "software_engineering", nil, 0},
		{"Software Engineer", "software_engineering", []string{"nodejs"}, 0},
		{"Software Developer", "software_engineering", []string{"nextjs"}, 0},
		{"Software Engineer", "software_engineering", []string{"python"}, 1},
		{"Software Engineer II", "software_engineering", []string{"python", "react"}, 0},
		{"Software Development Engineer 2", "software_engineering", []string{"python", "react"}, 0},
		{"Software Engineer", "frontend", []string{"react"}, 0},
		{"Software Engineer", "backend", []string{"python"}, 1},
		{"Software Engineer", "fullstack", []string{"nodejs"}, 0},
		{"Associate Software Engineer: (Implementation & Support)", "software_engineering", []string{"python", "react"}, 1},
		{"Python Support Engineer", "frontend", []string{"python"}, 1},
		{"React Support Engineer", "backend", []string{"react"}, 1},
		{"Frontend Support Engineer", "frontend", []string{"react"}, 1},
		{"Senior AI Workflow Automation Developer (n8n)", "software_engineering", []string{"python"}, 1},
		{"Software Engineer (React)", "software_engineering", nil, 0},
		{"Software Engineer — Backend", "software_engineering", nil, 0},
		{"Backend Engineer (Java)", "backend", []string{"java"}, 0},
		{"Software Engineer", "software_engineering", []string{"java"}, 1},
		{"React Native Developer", "mobile", []string{"react"}, 1},
		{"React Native Developer", "frontend", []string{"react"}, 1},
		{"React-Native Engineer", "fullstack", []string{"react"}, 1},
		{"React Native Developer", "", []string{"react"}, 1},
		{"React-Native Engineer", "software_engineering", []string{"react"}, 1},
		{"Python Data Analyst", "data_analytics", []string{"python"}, 1},
		{"ML Engineer", "ml_ai", []string{"python"}, 1},
		{"QA Engineer", "qa", []string{"typescript"}, 1},
		{"DevOps Engineer", "devops", []string{"python"}, 1},
		{"Sales Executive", "sales", []string{"react"}, 1},
		{"Front End Cashier", "", nil, 1},
		{"Front-End ASIC Designer", "", nil, 1},
		{"Python Trainer", "education", []string{"python"}, 1},
		{"Python Trainer", "", nil, 1},
		{"Unknown", "", nil, 1},
		{"Senior Software Developer", "software_engineering", []string{"nextjs", "nodejs", "typescript"}, 0},
		{"Senior Software Engineer", "software_engineering", []string{"react", "laravel"}, 0},
		{"Software Engineer", "", []string{"Node.js", "TypeScript"}, 0},
		{"Web Developer", "", []string{"react"}, 0},
		{"Application Developer", "", []string{"typescript"}, 0},
		{"Software Engineer", "software_engineering", nil, 1},
		{"Software Engineer", "software_engineering", []string{"react-native", "react", "typescript"}, 1},
		{"Software Engineer", "software_engineering", []string{"flutter", "typescript"}, 1},
		{"Software Automation Engineer", "software_engineering", []string{"react"}, 1},
		{"Implementation Software Engineer", "software_engineering", []string{"nodejs"}, 1},
		{"Sales Executive", "software_engineering", []string{"nodejs", "typescript"}, 1},
		{"QA Engineer", "frontend", []string{"nodejs", "typescript"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.title+"/"+tc.category, func(t *testing.T) {
			doc, err := FromJob(db.Job{Title: tc.title, Category: tc.category, Skills: tc.skills}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if doc.DeveloperPriority != tc.want {
				t.Errorf("priority = %d, want %d", doc.DeveloperPriority, tc.want)
			}
		})
	}
}

func TestDeveloperRanksRefreshAndStayOutOfPublicView(t *testing.T) {
	j := db.Job{ID: 1, Title: "Senior Frontend Developer", Category: "frontend", Seniority: "senior"}
	first, err := FromJob(j, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.DeveloperPriority != 0 || first.SeniorityRank != 3 {
		t.Fatalf("initial ranks: %+v", first)
	}
	j.Title, j.Category, j.Seniority = "Data Analyst", "data_analytics", ""
	j.Skills = []string{"python"}
	updated, err := FromJob(j, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DeveloperPriority != 1 || updated.SeniorityRank != 8 {
		t.Fatalf("updated ranks: %+v", updated)
	}
	for _, value := range []any{first, updated} {
		raw, _ := json.Marshal(value)
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["developer_priority"]; !ok {
			t.Fatal("zero rank must serialize")
		}
		if _, ok := fields["seniority_rank"]; !ok {
			t.Fatal("experience rank missing")
		}
	}
	raw, _ := json.Marshal(first.Job)
	var public map[string]any
	if err := json.Unmarshal(raw, &public); err != nil {
		t.Fatal(err)
	}
	if _, ok := public["developer_priority"]; ok {
		t.Fatal("internal priority leaked")
	}
	if _, ok := public["seniority_rank"]; ok {
		t.Fatal("internal experience rank leaked")
	}
}

func TestDeveloperSortSettings(t *testing.T) {
	s := facetSettings()
	for _, name := range []string{"developer_priority", "seniority_rank", "posted_at", "id"} {
		if !contains(s.SortableAttributes, name) {
			t.Errorf("missing sortable %s", name)
		}
	}
	if s.RankingRules[0] != "sort" {
		t.Fatal("explicit sort must precede word-count ranking")
	}
	for i, level := range []string{"intern", "junior", "middle", "senior", "lead", "staff", "principal", "c_level", "", "unknown"} {
		want := min(i, 8)
		if got := seniorityRank(level); got != want {
			t.Errorf("%s rank %d, want %d", level, got, want)
		}
	}
}

func TestDeveloperPriorityRefreshesWhenOnlySkillsChange(t *testing.T) {
	job := db.Job{ID: 77, Title: "Software Engineer", Category: "software_engineering", Skills: []string{"nodejs"}}
	first, err := FromJob(job, nil)
	if err != nil {
		t.Fatal(err)
	}
	job.Skills = []string{"sql"}
	second, err := FromJob(job, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.DeveloperPriority != 0 || second.DeveloperPriority != 1 {
		t.Fatalf("skill-only edit did not clear web priority: %d -> %d", first.DeveloperPriority, second.DeveloperPriority)
	}
}

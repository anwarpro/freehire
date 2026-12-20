package search

import (
	"slices"
	"strings"

	"github.com/strelov1/freehire/internal/dict/classify"
	"github.com/strelov1/freehire/internal/dict/skilltag"
	"github.com/strelov1/freehire/internal/dict/vocab"
	"github.com/strelov1/freehire/internal/dict/wordmatch"
)

// DeveloperSort orders relevant developer roles before other jobs, then by
// experience and effective posting date. ID makes pagination deterministic when
// dates tie. This is role affinity, independent of syllabus matches and reviews.
func DeveloperSort() []string {
	return []string{"developer_priority:asc", "seniority_rank:asc", "posted_at:desc", "id:asc"}
}

func developerPriority(title string, skills []string) int {
	lower := strings.ToLower(title)
	contains := func(term string) bool { return wordmatch.Contains(lower, term, wordmatch.UnicodeBoundary) }
	// Mobile and support titles do not become web-development roles through a
	// technology token or an outdated stored category.
	if contains("react native") || contains("react-native") || contains("support") {
		return 1
	}
	// The title establishes role context. Stored category labels cannot turn a
	// support, mobile, data or other non-development title into a web role.
	category := classify.Parse(title).Category
	switch category {
	case "frontend", "backend", "fullstack":
		return 0
	case "", "software_engineering":
		// Explicit title technology only promotes development roles. A Python data
		// analyst, React Native developer or QA role retains its own category.
	default:
		return 1
	}
	if !contains("developer") && !contains("engineer") {
		return 1
	}
	if contains("mern") || contains("react") {
		return 0
	}
	resolved := skilltag.Parse(title)
	for _, term := range []string{"react", "nextjs", "nodejs", "typescript", "python"} {
		if slices.Contains(resolved, term) {
			return 0
		}
	}
	// A generic software/web/application development title can establish the
	// role while normalized skills establish its web stack. A stack mention by
	// itself never establishes a development role.
	generic := (contains("software") && (contains("developer") || contains("engineer"))) ||
		((contains("web") || contains("application")) && contains("developer"))
	if !generic || contains("implementation") || contains("automation") {
		return 1
	}
	evidence := append(slices.Clone(skills), skilltag.Parse(strings.Join(skills, " "))...)
	has := func(token string) bool { return slices.Contains(evidence, token) }
	// React/TypeScript accompany mobile-only roles too. Without a web runtime
	// signal, those skills do not establish web development for a generic title.
	mobile := has("react-native") || has("flutter") || has("android") || has("ios")
	if has("nodejs") || has("nextjs") || (!mobile && (has("react") || has("typescript"))) {
		return 0
	}
	return 1
}

func seniorityRank(level string) int {
	if rank := slices.Index(vocab.SeniorityValues, level); rank >= 0 {
		return rank
	}
	return len(vocab.SeniorityValues)
}

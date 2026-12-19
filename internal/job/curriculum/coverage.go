package curriculum

import (
	"regexp"
	"slices"
	"strings"

	"github.com/strelov1/freehire/internal/dict/skilltag"
)

type textSegment struct{ text, kind string }
type CoverageItem struct {
	Skill    string `json:"skill"`
	JobText  string `json:"job_text"`
	Covered  bool   `json:"covered"`
	DepthGap bool   `json:"depth_gap"`
	Topic    *Topic `json:"topic,omitempty"`
}
type Assessment struct {
	Decision    string         `json:"decision"`
	Policy      string         `json:"policy"`
	SyllabusID  int64          `json:"syllabus_id"`
	Cohort      string         `json:"cohort"`
	Required    int            `json:"required"`
	Covered     int            `json:"covered"`
	Items       []CoverageItem `json:"items"`
	Unresolved  []string       `json:"unresolved"`
	Constraints []string       `json:"constraints"`
}

var conjunctions = regexp.MustCompile(`(?i),|\band\b|\s&\s`)
var alternatives = regexp.MustCompile(`(?i)\b(or|either)\b|\s/\s`)
var advanced = regexp.MustCompile(`(?i)\b(advanced|expert|expertise|production.experience|at scale|deep understanding|in.depth)\b`)
var constraints = regexp.MustCompile(`(?i)\b(years?|degree|bachelor|master|citizen|authorization|visa|relocat|residen|salary|senior)\b`)

func assessProfile(ct compiledTrack, segments []textSegment, evidence []Evidence, truncated bool) *Assessment {
	p := ct.track.Profile
	out := &Assessment{Decision: "needs_review", Policy: p.Policy, SyllabusID: p.SyllabusID, Cohort: p.Cohort, Items: []CoverageItem{}, Unresolved: []string{}, Constraints: []string{}}
	taught := ct.taught
	seen := map[string]int{}
	for _, seg := range segments {
		if constraints.MatchString(seg.text) && len(out.Constraints) < 12 {
			out.Constraints = union(out.Constraints, []string{cut(seg.text, 500)}, 12)
		}
		if seg.kind != "required" || requiredSection.MatchString(seg.text) {
			continue
		}
		tags := skilltag.Parse(seg.text)
		// Alias evidence supports curriculum-specific terms outside the shared dictionary.
		local := map[string]*Topic{}
		for _, ev := range evidence {
			if ev.Kind == "required" && matchesAlias(ct, ev.Skill, seg.text) {
				for i := range p.Topics {
					if p.Topics[i].Name == ev.Skill {
						local["course:"+ev.Skill] = &p.Topics[i]
					}
				}
			}
		}
		for key, topic := range local {
			known := false
			for _, tag := range tags {
				if taught[tag] == topic {
					known = true
				}
			}
			if !known {
				tags = append(tags, key)
			}
		}
		if len(tags) == 0 {
			if !eligibilityOnly(seg.text) && len(out.Unresolved) < 12 {
				out.Unresolved = union(out.Unresolved, []string{cut(seg.text, 500)}, 12)
			}
			continue
		}
		// An unfamiliar conjunct must not disappear merely because the same
		// requirement also mentions one familiar technology.
		if !alternatives.MatchString(seg.text) {
			for _, clause := range conjunctions.Split(seg.text, -1) {
				clause = strings.TrimSpace(clause)
				if clause == "" || constraints.MatchString(clause) {
					continue
				}
				recognized := len(skilltag.Parse(clause)) > 0
				if !recognized {
					for _, ev := range evidence {
						if ev.Kind == "required" && matchesAlias(ct, ev.Skill, clause) {
							recognized = true
							break
						}
					}
				}
				if !recognized {
					out.Unresolved = union(out.Unresolved, []string{cut(clause, 500)}, 12)
				}
			}
		}
		var items []CoverageItem
		for _, tag := range tags {
			// Suppress known negative phrases using the same literal evidence rules as
			// overlap matching; optional-only terms never become mandatory coverage.
			negated := false
			for _, alias := range append([]string{tag}, skilltag.Aliases(tag)...) {
				lower := strings.ToLower(seg.text)
				at := strings.Index(lower, strings.ToLower(alias))
				if at < 0 {
					continue
				}
				if negativeBefore.MatchString(lower[:at]) || negativeAfter.MatchString(lower[at+len(alias):]) {
					negated = true
					break
				}
			}
			if negated {
				continue
			}
			topic := taught[tag]
			if topic == nil {
				topic = local[tag]
			}
			item := CoverageItem{Skill: tag, JobText: cut(seg.text, 600), Topic: boundedTopic(topic)}
			item.Covered = topic != nil && depth(topic.Depth) >= 2
			item.DepthGap = topic != nil && (!item.Covered || advanced.MatchString(seg.text))
			if item.DepthGap {
				item.Covered = false
			}
			items = append(items, item)
		}
		if alternatives.MatchString(seg.text) && (len(items) > 2 || strings.Contains(strings.ToLower(seg.text), " and ")) {
			out.Unresolved = union(out.Unresolved, []string{cut(seg.text, 500)}, 12)
		} else if alternatives.MatchString(seg.text) && len(items) > 1 {
			// One explicitly accepted alternative is sufficient for that requirement.
			chosen := items[0]
			for _, item := range items {
				if item.Covered {
					chosen = item
					break
				}
			}
			names := []string{}
			for _, item := range items {
				names = append(names, item.Skill)
			}
			chosen.Skill = strings.Join(names, " OR ")
			items = []CoverageItem{chosen}
		}
		for _, item := range items {
			if index, exists := seen[item.Skill]; exists {
				// Every mandatory occurrence must be supported. A later advanced
				// requirement cannot be hidden by the first, easier occurrence.
				if out.Items[index].Covered && !item.Covered {
					out.Covered--
					out.Items[index] = item
				}
				continue
			}
			seen[item.Skill] = len(out.Items)
			out.Required++
			if item.Covered {
				out.Covered++
			}
			out.Items = append(out.Items, item)
		}
	}
	// Conservative launch policy: at least two explicit technical requirements,
	// all covered at practiced/applied depth, no unresolved requirement clauses.
	// Human calibration is required before loosening this threshold.
	if out.Required >= 2 && out.Required == out.Covered && len(out.Unresolved) == 0 && !truncated {
		out.Decision = "automatic"
	} else if out.Covered > 0 || len(evidence) > 0 {
		out.Decision = "partial"
	}
	slices.SortFunc(out.Items, func(a, b CoverageItem) int { return strings.Compare(a.Skill, b.Skill) })
	return out
}

func compileTaughtTopics(p *Profile) map[string]*Topic {
	taught := map[string]*Topic{}
	for i := range p.Topics {
		topic := &p.Topics[i]
		for _, alias := range append([]string{topic.Name}, topic.Aliases...) {
			for _, tag := range skilltag.Canonicalize([]string{alias}) {
				if old := taught[tag]; old == nil || depth(topic.Depth) > depth(old.Depth) {
					taught[tag] = topic
				}
			}
		}
	}
	return taught
}

// Persist concise syllabus references per posting instead of duplicating every
// lesson excerpt in every catalogue projection. Full detail stays in the profile.
func boundedTopic(topic *Topic) *Topic {
	if topic == nil {
		return nil
	}
	out := *topic
	out.Subtopics = out.Subtopics[:min(len(out.Subtopics), 6)]
	out.Evidence = out.Evidence[:min(len(out.Evidence), 2)]
	return &out
}
func matchesAlias(ct compiledTrack, skill, text string) bool {
	for _, cs := range ct.skills {
		if cs.skill.Name != skill {
			continue
		}
		for _, pattern := range cs.patterns {
			for _, at := range pattern.FindAllStringSubmatchIndex(text, -1) {
				if !embeddedDottedAlias(text, at[4], at[5]) && !negativeBefore.MatchString(text[:at[4]]) && !negativeAfter.MatchString(text[at[5]:]) {
					return true
				}
			}
		}
	}
	return false
}

// Years of experience are an eligibility constraint, but a line naming an
// unknown technology alongside those years must still block technical coverage.
var eligibilityTerms = regexp.MustCompile(`(?i)\b(degree|bachelor|master|citizen|authorization|visa|salary|relocat|residen)\b`)
var eligibilityWords = regexp.MustCompile(`[a-z]+`)

func eligibilityOnly(text string) bool {
	if !constraints.MatchString(text) {
		return false
	}
	if eligibilityTerms.MatchString(text) {
		return true
	}
	for _, word := range eligibilityWords.FindAllString(strings.ToLower(text), -1) {
		switch word {
		case "minimum", "at", "least", "up", "to", "years", "year", "of", "experience", "professional", "industry", "relevant", "commercial", "overall", "prior", "software", "engineering", "development", "work", "in", "required", "senior":
		default:
			return false
		}
	}
	return true
}

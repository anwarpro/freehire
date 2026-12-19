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
	Reason   string `json:"reason,omitempty"`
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
	SoftSkills  []string       `json:"soft_skills,omitempty"`
}

var advanced = regexp.MustCompile(`(?i)\b(advanced|expert|expertise|production.experience|at scale|deep understanding|in.depth)\b`)
var constraints = regexp.MustCompile(`(?i)\b(years?|degree|bachelor|master|citizen|authorization|visa|relocat|residen|salary|senior)\b`)

func assessProfile(ct compiledTrack, segments []textSegment, evidence []Evidence, truncated bool) *Assessment {
	p := ct.track.Profile
	out := &Assessment{Decision: "needs_review", Policy: p.Policy, SyllabusID: p.SyllabusID, Cohort: p.Cohort, Items: []CoverageItem{}, Unresolved: []string{}, Constraints: []string{}, SoftSkills: []string{}}
	seen := map[string]int{}
	for _, seg := range segments {
		if constraints.MatchString(seg.text) {
			out.Constraints = union(out.Constraints, []string{cut(seg.text, 500)}, 12)
		}
		if seg.kind == "preferred" && preferred.MatchString(seg.text) && explicitRequired.MatchString(seg.text) {
			out.Unresolved = union(out.Unresolved, []string{cut(seg.text, 500)}, 12)
			continue
		}
		if seg.kind != "required" || requiredSection.MatchString(seg.text) {
			continue
		}
		items, unknown, soft, eligibility := assessRequirement(ct, seg.text, 0)
		out.Unresolved = union(out.Unresolved, unknown, 12)
		out.SoftSkills = union(out.SoftSkills, soft, 12)
		out.Constraints = union(out.Constraints, eligibility, 12)
		for _, item := range items {
			if index, ok := seen[item.Skill]; ok {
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
	// Distinct covered technologies, not repeated OR groups, establish the minimum.
	distinct := map[string]bool{}
	for _, item := range out.Items {
		if item.Covered && item.Topic != nil {
			distinct[item.Topic.Name] = true
		}
	}
	if out.Required >= 2 && len(distinct) >= 2 && out.Required == out.Covered && len(out.Unresolved) == 0 && !truncated {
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
var qualificationWords = strings.Fields("a an the and or in of at to from with s b sc bsc bs ms msc phd bachelor bachelors master masters degree degrees diploma education computer science engineering electrical electronics information technology mathematics related field equivalent qualification qualifications final year students student recent graduates graduate university college pursuing currently enrollment enrolled required preferred higher accredited minimum years experience professional software development work authorization citizen citizenship visa salary usd eur bdt monthly annual per month year negotiable relocation residence resident")
var eligibilityWords = regexp.MustCompile(`[a-z]+`)

func eligibilityOnly(text string) bool {
	if !constraints.MatchString(text) {
		return false
	}
	if eligibilityTerms.MatchString(text) && onlyWords(text, qualificationWords) {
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

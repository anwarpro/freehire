package curriculum

import (
	"regexp"
	"slices"
	"strings"

	"github.com/strelov1/freehire/internal/dict/skilltag"
	"github.com/strelov1/freehire/internal/dict/wordmatch"
)

var logicalOperator = regexp.MustCompile(`(?i),\s*(and|as well as)\s+|\b(and|or)\b|,|\s&\s`)
var slashPair = regexp.MustCompile(`[^\s(),]+/[^\s(),]+`)
var complementarySlash = regexp.MustCompile(`(?i)^(html5?/css3?|git/github)$`)
var malformedLogical = regexp.MustCompile(`(?i)\b(and|or)\s*$|^(and|or)\b|\b(and|or)\s+(and|or)\b|,\s*$|,\s*,`)
var languagePair = regexp.MustCompile(`(?i)\b(JavaScript|JS)\s*/\s*(TypeScript|TS)\b`)
var languageRequirement = regexp.MustCompile(`(?i)^(english|bangla|bengali|german|french)\s*[: -]`)
var softCue = regexp.MustCompile(`(?i)communication|teamwork|team player|problem.solving|attention to detail|willingness to learn|learning mindset|work independently|analytical skills`)
var plainWords = regexp.MustCompile(`[a-z]+`)
var softWords = strings.Fields("a an the and or as well with in to of for your our be is are have ability able good strong excellent effective clear written verbal spoken communication communicate skills skill teamwork team player work working independently independently analytical analysis problem solving mindset attention detail clean ui eye sharp commitment high quality code willingness willing learn learning new technologies technical improve ownership responsible dedicated attitude self motivated proactive fast questions ask help when needed logical thinking required requirements excellent")
var languageWords = strings.Fields("english bangla bengali german french upper intermediate lower fluent fluency native basic advanced professional proficiency proficient written verbal spoken speak read write required level b c")

func onlyWords(text string, allowed []string) bool {
	for _, w := range plainWords.FindAllString(strings.ToLower(text), -1) {
		if !slices.Contains(allowed, w) {
			return false
		}
	}
	return true
}

// Classify only complete nontechnical clauses. A mixed or unknown technical
// conjunct remains visible and cannot be discarded by a soft-skill keyword.
var projectCue = regexp.MustCompile(`(?i)\b(portfolio|projects?|term papers?)\b`)
var projectWords = strings.Fields("a an the and or as well with in to of for at least one two your our you have has availability available term papers academic personal open source portfolio project projects that were was built developed home training purposes show us can meaningful explain technical decisions challenges depth previous internship work sample samples github code")
var requirementFrame = regexp.MustCompile(`(?i)^(required\s*:\s*|(?:strong |solid |basic |working |good |hands.on )?(?:knowledge|understanding|experience|familiarity) (?:with|of|in)\s+)|\s+required[.: ]*$`)

var negativeListTail = regexp.MustCompile(`(?i)\b(?:(?:is|are)\s+)?not\s+(?:strictly\s+)?(?:required|needed|necessary|mandatory|essential)[.! ]*$`)

func framedText(text string) string {
	if negativeListTail.MatchString(text) {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(requirementFrame.ReplaceAllString(text, ""))
}

func separateRequirement(ct compiledTrack, text string) (soft, eligibility bool) {
	if len(requirementTags(ct, text)) > 0 {
		return false, false
	}
	if languageRequirement.MatchString(text) && onlyWords(text, languageWords) {
		return false, true
	}
	if softCue.MatchString(text) && onlyWords(text, softWords) {
		return true, false
	}
	if projectCue.MatchString(text) && onlyWords(text, projectWords) {
		return false, true
	}
	return false, eligibilityOnly(text)
}

// splitLogical reads only operators outside parentheses. Mixed ungrouped AND/OR
// remains ambiguous; explicit parentheses supply the employer's grouping.
func splitLogical(text string) (parts []string, op string, ambiguous bool) {
	text = strings.TrimSpace(text)
	depth := 0
	positions := [][2]int{}
	hasAnd, hasOr := false, false
	strong := [][2]int{}
	cursor := 0
	for _, at := range logicalOperator.FindAllStringIndex(text, -1) {
		for _, r := range text[cursor:at[0]] {
			if r == '(' {
				depth++
			}
			if r == ')' {
				depth--
			}
			if depth < 0 {
				return nil, "", true
			}
		}
		cursor = at[1]
		if depth != 0 {
			continue
		}
		word := strings.ToLower(strings.TrimSpace(text[at[0]:at[1]]))
		if word == "or" {
			hasOr = true
		} else if word != "," {
			hasAnd = true
		}
		positions = append(positions, [2]int{at[0], at[1]})
		if len(positions) > 32 {
			return nil, "", true
		}
		if strings.HasPrefix(word, ",") && word != "," {
			strong = append(strong, [2]int{at[0], at[1]})
		}
	}
	for _, r := range text[cursor:] {
		if r == '(' {
			depth++
		}
		if r == ')' {
			depth--
		}
		if depth < 0 {
			return nil, "", true
		}
	}
	if depth != 0 {
		return nil, "", true
	}
	if len(strong) > 0 {
		positions = strong
		hasOr = false
		hasAnd = true
	}
	if hasAnd && hasOr {
		return nil, "", true
	}
	if len(positions) == 0 {
		return nil, "", false
	}
	op = "and"
	if hasOr {
		op = "or"
	}
	last := 0
	for _, at := range positions {
		part := strings.TrimSpace(text[last:at[0]])
		if part != "" {
			parts = append(parts, part)
		}
		last = at[1]
	}
	if part := strings.TrimSpace(text[last:]); part != "" {
		parts = append(parts, part)
	}
	return parts, op, len(parts) > 16
}

func unwrapGroup(text string) string {
	for strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") {
		depth := 0
		whole := true
		for i, r := range text {
			if r == '(' {
				depth++
			}
			if r == ')' {
				depth--
			}
			if depth == 0 && i < len(text)-1 {
				whole = false
				break
			}
		}
		if !whole {
			break
		}
		text = strings.TrimSpace(text[1 : len(text)-1])
	}
	return text
}

func assessRequirement(ct compiledTrack, text string, level int) (items []CoverageItem, unknown, soft, eligibility []string) {
	if level > 4 {
		return nil, []string{cut(text, 500)}, nil, nil
	}
	text = strings.TrimSpace(text)
	if at := negativeListTail.FindStringIndex(text); at != nil && !explicitRequired.MatchString(text[:at[0]]) {
		return nil, nil, nil, nil
	}
	if s, e := separateRequirement(ct, text); s {
		return nil, nil, []string{cut(text, 500)}, nil
	} else if e {
		return nil, nil, nil, []string{cut(text, 500)}
	}
	// JS/TS is a conventional language alternative. HTML/CSS and arbitrary
	// slashes are not silently interpreted as alternatives.
	expression := languagePair.ReplaceAllString(framedText(text), "($1 or $2)")
	expression = unwrapGroup(expression)
	if malformedLogical.MatchString(expression) {
		return baseRequirement(ct, text), []string{cut(text, 500)}, nil, nil
	}
	for _, cs := range ct.skills {
		for _, alias := range cs.skill.Aliases {
			if strings.EqualFold(alias, expression) {
				return baseRequirement(ct, text), nil, nil, nil
			}
		}
	}
	for _, pair := range slashPair.FindAllString(expression, -1) {
		if !complementarySlash.MatchString(pair) && len(skilltag.Canonicalize([]string{pair})) != 1 {
			return baseRequirement(ct, text), []string{cut(text, 500)}, nil, nil
		}
	}
	parts, op, ambiguous := splitLogical(expression)
	if ambiguous {
		base := baseRequirement(ct, text)
		return base, []string{cut(text, 500)}, nil, nil
	}
	if len(parts) > 1 {
		if op == "and" {
			for _, part := range parts {
				a, b, c, d := assessRequirement(ct, part, level+1)
				items = append(items, a...)
				unknown = append(unknown, b...)
				soft = append(soft, c...)
				eligibility = append(eligibility, d...)
			}
			// Preserve the complete source clause as the evidence and depth context.
			for i := range items {
				items[i].JobText = cut(text, 600)
				if leadingAdvanced(text) && items[i].Topic != nil {
					items[i].Covered = false
					items[i].DepthGap = true
				}
			}
			return
		}
		var branches []CoverageItem
		for _, part := range parts {
			a, b, c, d := assessRequirement(ct, part, level+1)
			if len(a) != 1 || len(b) > 0 || len(c) > 0 || len(d) > 0 {
				return baseRequirement(ct, text), []string{cut(text, 500)}, nil, nil
			}
			branches = append(branches, a[0])
		}
		chosen := branches[0]
		names := []string{}
		for _, b := range branches {
			names = append(names, b.Skill)
			if b.Covered && !chosen.Covered {
				chosen = b
			}
		}
		slices.Sort(names)
		chosen.Skill = strings.Join(names, " OR ")
		chosen.JobText = cut(text, 600)
		if leadingAdvanced(text) && chosen.Topic != nil {
			chosen.Covered = false
			chosen.DepthGap = true
		}
		return []CoverageItem{chosen}, nil, nil, nil
	}
	items = baseRequirement(ct, text)
	if len(items) == 0 {
		unknown = []string{cut(text, 500)}
	}
	return
}

// requirementTags reuses dictionary canonicalization for an explicit matched
// curriculum alias. It does not relax the dictionary's ordinary-prose gate.
func requirementTags(ct compiledTrack, text string) []string {
	tags := skilltag.Parse(text)
	if apiSurface.MatchString(text) && (apiConsume.MatchString(text) || apiBuild.MatchString(text) || restAPI.MatchString(text)) {
		if !slices.Contains(tags, "api") {
			tags = append(tags, "api")
		}
		if restAPI.MatchString(text) && !slices.Contains(tags, "rest") {
			tags = append(tags, "rest")
		}
	}
	if len(tags) == 0 {
		tags = skilltag.Canonicalize([]string{framedText(text)})
	}
	for _, t := range ct.track.Profile.Topics {
		if !matchesAlias(ct, t.Name, text) {
			continue
		}
		key := "course:" + t.Name
		if keys := skilltag.Canonicalize([]string{t.Name}); len(keys) == 1 {
			key = keys[0]
		}
		if !slices.Contains(tags, key) {
			tags = append(tags, key)
		}
	}
	slices.Sort(tags)
	return tags
}

func baseRequirement(ct compiledTrack, text string) []CoverageItem {
	items := []CoverageItem{}
	for _, tag := range requirementTags(ct, text) {
		if negatedRequirementTag(ct, tag, text) {
			continue
		}
		topic := ct.taught[tag]
		if strings.HasPrefix(tag, "course:") {
			for i := range ct.track.Profile.Topics {
				if ct.track.Profile.Topics[i].Name == strings.TrimPrefix(tag, "course:") {
					topic = &ct.track.Profile.Topics[i]
				}
			}
		}
		topic = apiTopic(ct, tag, text, topic)
		item := CoverageItem{Skill: tag, JobText: cut(text, 600), Topic: boundedTopic(topic)}
		if (tag == "api" || tag == "rest") && topic == nil {
			item.Reason = "Review the required API operation and supporting curriculum citation"
		}
		item.Covered = topic != nil && depth(topic.Depth) >= 2
		item.DepthGap = topic != nil && (!item.Covered || advanced.MatchString(text))
		if item.DepthGap {
			item.Covered = false
		}
		items = append(items, item)
	}
	return items
}

var apiSurface = regexp.MustCompile(`(?i)\bapis?\b`)
var restAPI = regexp.MustCompile(`(?i)\brest(ful)?[ -]+apis?\b`)
var apiConsume = regexp.MustCompile(`(?i)\b(consum\w*|integrat\w*|call\w*|fetch\w*|load\w*)\b`)
var apiBuild = regexp.MustCompile(`(?i)\b(design\w*|develop\w*|build\w*|creat\w*|implement\w*|architecture|architect|server|endpoints?)\b`)
var apiData = regexp.MustCompile(`(?i)\b(api|fetch|json|endpoint)\b`)
var restSource = regexp.MustCompile(`(?i)\brest(ful)?\b`)

// API testing, browser storage APIs and generic framework experience are not
// aliases for API integration/design. Only named, source-backed capabilities
// in the reviewed profile can satisfy the corresponding job operation.
func apiTopic(ct compiledTrack, tag, text string, existing *Topic) *Topic {
	if tag != "api" && tag != "rest" {
		return existing
	}
	existing = nil
	consume, build := apiConsume.MatchString(text), apiBuild.MatchString(text)
	if consume == build {
		return nil
	} // unclear or mixed operation needs review
	for i := range ct.track.Profile.Topics {
		t := &ct.track.Profile.Topics[i]
		name := strings.ToLower(t.Name)
		eligible := (consume && strings.Contains(name, "api integration")) || (build && strings.Contains(name, "api development"))
		source := strings.Join(t.Evidence, " ")
		if !eligible || !apiData.MatchString(source) {
			continue
		}
		// REST is narrower than API; require literal REST evidence in this topic.
		if tag == "rest" && !restSource.MatchString(strings.Join(append(t.Subtopics, source), " ")) {
			continue
		}
		if existing == nil || depth(t.Depth) > depth(existing.Depth) {
			existing = t
		}
	}
	return existing
}

func leadingAdvanced(text string) bool {
	if at := logicalOperator.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	return advanced.MatchString(text)
}

func negatedRequirementTag(ct compiledTrack, tag, text string) bool {
	surfaces := append([]string{tag}, skilltag.Aliases(tag)...)
	for _, t := range ct.track.Profile.Topics {
		if "course:"+t.Name == tag {
			surfaces = append(surfaces, t.Aliases...)
		}
	}
	negative, positive := false, false
	for _, surface := range surfaces {
		if surface == "" {
			continue
		}
		lower, needle := strings.ToLower(text), strings.ToLower(surface)
		offset := 0
		for offset < len(lower) {
			i := strings.Index(lower[offset:], needle)
			if i < 0 {
				break
			}
			start := offset + i
			end := start + len(needle)
			offset = end
			if !wordmatch.UnicodeBoundary(lower, start, end) || (start > 0 && lower[start-1] == '_') || (end < len(lower) && lower[end] == '_') || embeddedDottedAlias(lower, start, end) {
				continue
			}
			if negativeBefore.MatchString(lower[:start]) || negativeAfter.MatchString(lower[end:]) {
				negative = true
			} else {
				positive = true
			}
		}
	}
	return negative && !positive
}

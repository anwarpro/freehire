package jobfacts

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/strelov1/freehire/internal/job/reqextract"
	xhtml "golang.org/x/net/html"
)

var (
	experienceRange = regexp.MustCompile(`\b(\d{1,2})\s*(?:-|–|—|to)\s*(\d{1,2})\s*(?:years?|yrs?)\b`)
	experiencePlain = regexp.MustCompile(`\b(\d{1,2})\s*\+?\s*(?:years?|yrs?)\b`)
	agePrefix       = regexp.MustCompile(`\b(?:age(?:\s+(?:requirements?|limit))?|aged|ages)\s*(?:[:\-–—]\s*)?(?:(?:must be|should be|is)\s*)?(?:(?:between|from|at least|at most|not more than|not less than|up to|over|under|above|below|min(?:imum)?\.?|max(?:imum)?\.?)\s*)?\d{1,3}(?:\s*(?:[-–—]|to|and)\s*\d{1,3})?\s*\+?\s*(?:years?|yrs?)?`)
	ageSuffix       = regexp.MustCompile(`\b\d{1,3}(?:\s*(?:[-–—]|to|and)\s*\d{1,3})?\s*\+?\s*(?:years?|yrs?)\s*(?:of\s+age|old)\b`)
)

// ExperienceYearsMin is the conservative floor used by filtering and matching.
// Age requirements are excluded before any year figures are considered.
func ExperienceYearsMin(description string) *int {
	min, _ := ExperienceYears(description)
	return min
}

// ExperienceYears returns the required experience floor and an explicitly stated
// upper bound associated with that floor. Competing bounds at the same floor
// leave the upper bound unstated rather than manufacturing a range.
func ExperienceYears(description string) (min, max *int) {
	s := maskOptionalClauses(strings.ToLower(experienceText(reqextract.MaskPreferred(description))))
	s = ageSuffix.ReplaceAllString(s, " ")
	s = agePrefix.ReplaceAllString(s, " ")
	consider := func(n int, upper *int) {
		if n < 0 || n > experienceCap {
			return
		}
		if min == nil || n < *min {
			v := n
			min = &v
			max = upper
			return
		}
		if n == *min && (upper == nil || max == nil || *upper != *max) {
			max = nil
		}
	}
	if statesNoExperience(s) {
		consider(0, nil)
	}
	ranges := experienceRange.FindAllStringSubmatchIndex(s, -1)
	for _, r := range ranges {
		lo, _ := strconv.Atoi(s[r[2]:r[3]])
		hi, _ := strconv.Atoi(s[r[4]:r[5]])
		if hi < lo || hi > experienceCap {
			continue
		}
		consider(lo, &hi)
	}
	for _, r := range experiencePlain.FindAllStringSubmatchIndex(s, -1) {
		inRange := false
		for _, span := range ranges {
			if r[0] >= span[0] && r[1] <= span[1] {
				inRange = true
				break
			}
		}
		if inRange {
			continue
		}
		n, _ := strconv.Atoi(s[r[2]:r[3]])
		consider(n, nil)
	}
	return min, max
}

// Preserve block boundaries so optional/age labels do not swallow neighbouring
// requirements. Inline formatting and entities cannot split a year expression;
// attributes and non-visible script/style content never become experience.
func experienceText(s string) string {
	z := xhtml.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	hidden := ""
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		if tt == xhtml.TextToken {
			if hidden == "" {
				b.Write(z.Text())
			}
			continue
		}
		if tt != xhtml.StartTagToken && tt != xhtml.EndTagToken && tt != xhtml.SelfClosingTagToken {
			continue
		}
		name, _ := z.TagName()
		tag := string(name)
		if hidden != "" {
			if tt == xhtml.EndTagToken && tag == hidden {
				hidden = ""
			}
			continue
		}
		if tt == xhtml.StartTagToken && (tag == "script" || tag == "style" || tag == "noscript") {
			hidden = tag
			continue
		}
		switch tag {
		case "p", "li", "div", "br", "h1", "h2", "h3", "h4", "h5", "h6", "tr", "section":
			b.WriteByte('\n')
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, b.String())
}

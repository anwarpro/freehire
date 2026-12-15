package sources

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

type careerFixture map[string]string

func (f careerFixture) GetHTML(_ context.Context, u string) (*html.Node, error) {
	s, ok := f[u]
	if !ok {
		return nil, fmt.Errorf("unreadable fixture")
	}
	return html.Parse(strings.NewReader(s))
}
func TestCompanyCareerPagesPaginationAndIdentity(t *testing.T) {
	fixture := careerFixture{
		"https://example.test/careers":        `<a class="job" href="/job/a">A</a><a rel="next" href="/careers?page=2">Next</a>`,
		"https://example.test/careers?page=2": `<a class="job" href="/job/a">A</a><a class="job" href="/job/b">B</a>`,
		"https://example.test/job/a":          `<h1>Python Engineer</h1><article>Build Python APIs<script>alert(1)</script></article>`,
		"https://example.test/job/b":          `<h1>React Engineer</h1><article>Build interfaces</article>`,
	}
	e := CompanyEntry{Company: "Example BD", Provider: "careerpage", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", Next: `a[rel="next"]`, DefaultLocation: "Dhaka, Bangladesh"}}
	first, err := NewCompanyCareerPage(fixture).Fetch(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].ExternalID == first[1].ExternalID || first[0].Title != "Python Engineer" || strings.Contains(first[0].Description, "script") {
		t.Fatalf("bad jobs: %+v", first)
	}
	fixture["https://example.test/job/a"] = `<h1>Updated Python Engineer</h1><article>Updated requirements</article>`
	second, err := NewCompanyCareerPage(fixture).Fetch(context.Background(), e)
	if err != nil || second[0].ExternalID != first[0].ExternalID || second[0].Title == first[0].Title {
		t.Fatalf("identity changed on update: %+v %v", second, err)
	}
	fixture["https://example.test/careers?page=2"] = `<title>Please wait</title>`
	if _, err := NewCompanyCareerPage(fixture).Fetch(context.Background(), e); err == nil {
		t.Fatal("accepted a challenge on a later page")
	}
}
func TestCompanyCareerPagesEmptyOrChangedMarkup(t *testing.T) {
	e := CompanyEntry{Company: "Empty", Provider: "careerpage", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", EmptyText: "No current openings"}}
	f := careerFixture{e.Board: `<main>No current openings</main>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("explicit empty listing: %v", err)
	}
	f[e.Board] = `<main>Checking your browser</main>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("challenge counted as empty")
	}
	f[e.Board] = `<a class="job" href="https://other.test/job/1">Job</a>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("unexpected detail host accepted")
	}
}
func TestCompanyCareerPagesStructuredJobsAndValidation(t *testing.T) {
	e := CompanyEntry{Company: "Example", Provider: "careerpage", Board: "https://example.test/careers"}
	f := careerFixture{e.Board: `<script type="application/ld+json">{"@graph":[{"@type":"JobPosting","title":"Go Engineer","url":"https://example.test/job/1","description":"Build APIs","datePosted":"2026-01-01","validThrough":"2020-01-01"}]}</script>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || !jobs[0].Removed {
		t.Fatalf("invalid structured jobs: %+v %v", jobs, err)
	}
	for _, raw := range []string{"http://example.test/jobs", "https://user:secret@example.test/jobs", "https://example.test:8080/jobs", "javascript:alert(1)"} {
		if _, err := CareerPageURL(raw); err == nil {
			t.Fatalf("accepted invalid URL %s", raw)
		}
	}
	if err := (CareerPageConfig{Links: "[bad"}).Validate(); err == nil {
		t.Fatal("invalid selector accepted")
	}
}

func TestCareerDeadlineKeepsFutureInstants(t *testing.T) {
	raw := "2035-11-05T17:59:59Z"
	at := careerDeadline(raw)
	if at == nil || at.Format("2006-01-02T15:04:05Z07:00") != raw {
		t.Fatal("future deadline was dropped")
	}
	if careerDeadline("2035-11-05").Day() != 6 {
		t.Fatal("date-only deadline is not inclusive")
	}
}

func TestCompanyCareerStructuredFieldsUseExistingSchemaMapping(t *testing.T) {
	raw := []byte(`{"@type":"JobPosting","title":"Python Engineer","description":"Build services","url":"https://example.test/job/1","datePosted":"2020-01-01T12:00:00Z","validThrough":"2035-11-05T17:59:59Z","hiringOrganization":{"name":"Actual BD Employer"},"jobLocation":{"address":{"addressLocality":"Dhaka","addressCountry":"BD"}},"employmentType":"FULL_TIME"}`)
	job, err := careerLD(raw, CompanyEntry{Company: "Board label"}, "https://example.test/job/1", "")
	if err != nil || job.Company != "Actual BD Employer" || job.Location == "" || len(job.Countries) != 1 || job.Countries[0] != "bd" || job.ApplicationDeadline == nil || job.PostedAt == nil || job.EmploymentType != "full_time" {
		t.Fatalf("structured source facts lost: %+v %v", job, err)
	}
}

func TestCareerHTMLDeadlinesProtectExpiry(t *testing.T) {
	for _, tc := range []struct {
		name, markup, format, zone, want string
		removed                          bool
	}{
		{"Bangladesh inclusive day", `<span class="deadline">Deadline: 30/10/2020</span>`, "day_month_year", "Asia/Dhaka", "2020-10-30T18:00:00Z", true},
		{"future month name", `<span class="deadline">31 December, 2035</span>`, "day_month_name_year", "Asia/Dhaka", "2035-12-31T18:00:00Z", false},
		{"timestamp datetime wins", `<time class="deadline" datetime="2035-11-05T17:59:59Z">old text</time>`, "iso", "Asia/Dhaka", "2035-11-05T17:59:59Z", false},
		{"default UTC", `<time class="deadline">2035-11-05</time>`, "", "", "2035-11-06T00:00:00Z", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := CompanyEntry{Company: "Example", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", Deadline: ".deadline", DeadlineFormat: tc.format, DeadlineTimezone: tc.zone}}
			f := careerFixture{e.Board: `<a class="job" href="/job/1">Engineer</a>`, "https://example.test/job/1": `<h1>Engineer</h1><article>Build APIs</article>` + tc.markup}
			jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
			if err != nil || len(jobs) != 1 {
				t.Fatalf("jobs=%+v err=%v", jobs, err)
			}
			j := jobs[0]
			if j.ApplicationDeadline == nil || j.ApplicationDeadline.UTC().Format("2006-01-02T15:04:05Z") != tc.want || j.Removed != tc.removed {
				t.Fatalf("incorrect expiry: %+v", j)
			}
		})
	}
}
func TestCareerHTMLDeadlineChangesFailTheBoard(t *testing.T) {
	e := CompanyEntry{Company: "Example", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", Deadline: ".deadline", DeadlineFormat: "day_month_year"}}
	for _, markup := range []string{``, `<span class="deadline">not stated</span>`, `<span class="deadline">31/02/2035</span>`, `<span class="deadline">01/02/2035</span><span class="deadline">02/03/2035</span>`} {
		f := careerFixture{e.Board: `<a class="job" href="/job/1">Engineer</a>`, "https://example.test/job/1": `<h1>Engineer</h1><article>Build APIs</article>` + markup}
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted changed deadline: %s", markup)
		}
	}
	for _, cfg := range []CareerPageConfig{
		{Body: "article", Deadline: ".deadline", DeadlineFormat: "guess"},
		{Body: "article", Deadline: ".deadline", DeadlineTimezone: "Unknown/Zone"},
		{DeadlineFormat: "day_month_year"},
		{Deadline: ".deadline"},
		{Body: "article", Deadline: ".deadline"},
	} {
		if cfg.Validate() == nil {
			t.Fatalf("invalid deadline config accepted: %+v", cfg)
		}
	}
}

func TestCareerHTMLDeadlineCannotBeBypassedByListingStructuredData(t *testing.T) {
	e := CompanyEntry{Company: "Example", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", Deadline: ".deadline"}}
	f := careerFixture{e.Board: `<script type="application/ld+json">{"@type":"JobPosting","title":"Engineer","description":"Build APIs"}</script>`}
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("configured deadline was bypassed by unrelated listing structured data")
	}
}

func TestCareerHTMLExplicitlyOptionalDeadlines(t *testing.T) {
	cfg := CareerPageConfig{Links: "a.job", Body: "article", Deadline: ".deadline", DeadlineOptional: true, DeadlineFormat: "day_month_name_year", DeadlineTimezone: "Asia/Dhaka"}
	e := CompanyEntry{Company: "Employer", Board: "https://example.test/careers", CareerPage: &cfg}
	f := careerFixture{e.Board: `<a class="job" href="/job/1">Engineer</a>`, "https://example.test/job/1": `<h1>Engineer</h1><article>Build APIs</article>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].ApplicationDeadline != nil || jobs[0].Removed {
		t.Fatalf("missing published date must stay unknown: %+v %v", jobs, err)
	}
	f["https://example.test/job/1"] += `<p class="deadline">Deadline: 10 January, 2020</p>`
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || !jobs[0].Removed || jobs[0].ApplicationDeadline == nil {
		t.Fatalf("optional cannot discard a published expired date: %+v %v", jobs, err)
	}
	for _, markup := range []string{`<p class="deadline">Deadline: unknown</p>`, `<p class="deadline">10 January, 2035</p><p class="deadline">11 January, 2035</p>`} {
		f["https://example.test/job/1"] = `<h1>Engineer</h1><article>Build APIs</article>` + markup
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
			t.Fatal("optional accepted malformed or ambiguous deadline")
		}
	}
	if (CareerPageConfig{DeadlineOptional: true}).Validate() == nil {
		t.Fatal("optional deadline without selector accepted")
	}
}

func TestCareerEmployerCategoryMappings(t *testing.T) {
	e := CompanyEntry{Company: "Employer", Provider: "careerpage", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{Links: "a.job", Body: "article", Category: ".category", CategoryMap: map[string]string{" SQA ": "qa"}}}
	f := careerFixture{e.Board: `<a class="job" href="/role">Role</a>`, "https://example.test/role": `<h1>Senior SQA Engineer</h1><article>Software testing responsibilities</article><p class="category">sqa</p>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Category != "qa" {
		t.Fatalf("employer mapping: %+v %v", jobs, err)
	}
	id := jobs[0].ExternalID
	f["https://example.test/role"] = `<h1>Software Engineer</h1><article>Development responsibilities</article><p class="category">Engineering</p>`
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Category != "" || jobs[0].ExternalID != id {
		t.Fatalf("unmapped label or identity: %+v %v", jobs, err)
	}
	for _, markup := range []string{"", `<p class="category"> </p>`, `<p class="category">SQA</p><p class="category">Engineering</p>`} {
		f["https://example.test/role"] = `<h1>Role</h1><article>Responsibilities</article>` + markup
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted missing/ambiguous category: %q", markup)
		}
	}
	f[e.Board] = `<script type="application/ld+json">{"@type":"JobPosting","title":"Unrelated","description":"Unrelated"}</script>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("structured data bypassed the configured category contract")
	}
}

func TestCareerCategoryMappingValidation(t *testing.T) {
	for _, cfg := range []CareerPageConfig{
		{Category: ".category"},
		{CategoryMap: map[string]string{"SQA": "qa"}},
		{Links: "a", Body: "article", Category: "[invalid"},
		{Links: "a", Body: "article", Category: "p", CategoryMap: map[string]string{"SQA": "unknown"}},
		{Links: "a", Body: "article", Category: "p", CategoryMap: map[string]string{" ": "qa"}},
		{Links: "a", Body: "article", Category: "p", CategoryMap: map[string]string{"SQA": "qa", " sqa ": "backend"}},
	} {
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted invalid mapping: %+v", cfg)
		}
	}
	cfg := CareerPageConfig{Links: "a", Body: "article", Category: "p", CategoryMap: map[string]string{}}
	for i := 0; i < 31; i++ {
		cfg.CategoryMap[fmt.Sprint(i)] = "qa"
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("accepted oversized map")
	}
}

func TestCareerEnglishDeadlines(t *testing.T) {
	for _, raw := range []string{"31 December 2026", "31 December, 2026", "31 Dec, 2026", "December 31, 2026", "31st December 2026", "December 31st, 2026", "31 dec 2026"} {
		t.Run(raw, func(t *testing.T) {
			doc, _ := html.Parse(strings.NewReader("<time>" + raw + "</time>"))
			at, err := careerHTMLDeadline(doc, CareerPageConfig{Deadline: "time", DeadlineFormat: "english_date", DeadlineTimezone: "Asia/Dhaka"})
			if err != nil || at == nil || at.UTC().Format("2006-01-02T15:04:05Z") != "2026-12-31T18:00:00Z" {
				t.Fatalf("deadline %q: %v %v", raw, at, err)
			}
		})
	}
	for _, raw := range []string{"31 February 2026", "01/02/2026", "31 December 2026 or 1 January 2027", "tomorrow", "31 December 2026 12:00", "31 December 2026 UTC"} {
		doc, _ := html.Parse(strings.NewReader("<time>" + raw + "</time>"))
		if _, err := careerHTMLDeadline(doc, CareerPageConfig{Deadline: "time", DeadlineFormat: "english_date"}); err == nil {
			t.Fatalf("accepted ambiguous/unreadable date %q", raw)
		}
	}
}

func TestCareerApplicationStatusNotices(t *testing.T) {
	cfg := &CareerPageConfig{Links: "a.job", Body: "article", Status: "aside", StatusMap: map[string]string{"Apply for this position": "open", "Applications are currently closed for this role.": "closed"}, Deadline: "time", DeadlineOptional: true}
	e := CompanyEntry{Company: "Employer", Provider: "careerpage", Board: "https://example.test/careers", CareerPage: cfg}
	f := careerFixture{e.Board: `<a class="job" href="/role">Role</a>`, "https://example.test/role": `<h1>Engineer</h1><article>Full responsibilities</article><aside>Applications are currently closed for this role.</aside>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || !jobs[0].Removed || jobs[0].ApplicationDeadline != nil {
		t.Fatalf("closed without guessed deadline: %+v %v", jobs, err)
	}
	id := jobs[0].ExternalID
	f["https://example.test/role"] = `<h1>Engineer</h1><article>Full responsibilities</article><aside><script>Applications are currently closed for this role.</script><p>Apply for this position</p></aside>`
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Removed || jobs[0].ExternalID != id {
		t.Fatalf("open state/script/identity: %+v %v", jobs, err)
	}
	f["https://example.test/role"] += `<time datetime="2020-01-01"></time>`
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || !jobs[0].Removed {
		t.Fatalf("open state overrode expiry: %+v %v", jobs, err)
	}
	for _, markup := range []string{"", `<aside>Unknown status</aside>`, `<aside>Apply for this position. Applications are currently closed for this role.</aside>`, `<aside>Apply for this position</aside><aside>Apply for this position</aside>`} {
		f["https://example.test/role"] = `<h1>Engineer</h1><article>Responsibilities</article>` + markup
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
			t.Fatalf("accepted unverified state %q", markup)
		}
	}
	f[e.Board] = `<script type="application/ld+json">{"@type":"JobPosting","title":"Unrelated","description":"Unrelated"}</script>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("structured listing bypassed status verification")
	}
}

func TestCareerApplicationStatusValidation(t *testing.T) {
	for _, cfg := range []CareerPageConfig{
		{Status: "aside", StatusMap: map[string]string{"Applications are closed": "closed"}},
		{Links: "a", Body: "article", Status: "aside"},
		{Links: "a", Body: "article", StatusMap: map[string]string{"Applications are closed": "closed"}},
		{Links: "a", Body: "article", Status: "aside", StatusMap: map[string]string{"Applications are closed": "maybe"}},
		{Links: "a", Body: "article", Status: "aside", StatusMap: map[string]string{" ": "closed"}},
		{Links: "a", Body: "article", Status: "aside", StatusMap: map[string]string{"Applications are closed": "closed", " applications  are CLOSED ": "open"}},
	} {
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted status configuration %+v", cfg)
		}
	}
	cfg := CareerPageConfig{Links: "a", Body: "article", Status: "aside", StatusMap: map[string]string{}}
	for i := 0; i < 11; i++ {
		cfg.StatusMap[fmt.Sprintf("Explicit notice %d", i)] = "closed"
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("accepted oversized state map")
	}
}

func TestCareerStructuredDetailUsesHTMLLocationFallback(t *testing.T) {
	cfg := &CareerPageConfig{Links: "a.job", Location: ".workplace", DefaultLocation: "Fallback City"}
	e := CompanyEntry{Company: "Employer", Provider: "careerpage", Board: "https://example.test/careers", CareerPage: cfg}
	f := careerFixture{e.Board: `<a class="job" href="/role">Role</a>`, "https://example.test/role": `<p class="workplace">Dhaka</p><script type="application/ld+json">{"@type":"JobPosting","title":"WordPress Developer","description":"Full published responsibilities","datePosted":"2021-12-15T08:09:48Z","jobLocation":{"@type":"Place","address":"Dhaka"}}</script>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Location != "Dhaka" || jobs[0].PostedAt == nil || jobs[0].PostedAt.Year() != 2021 || jobs[0].Description != "Full published responsibilities" {
		t.Fatalf("lost structured facts/fallback: %+v %v", jobs, err)
	}
	f["https://example.test/role"] = `<p class="workplace">Dhaka</p><script type="application/ld+json">{"@type":"JobPosting","title":"Developer","description":"Full published responsibilities","jobLocation":{"@type":"Place","address":{"addressLocality":"London","addressCountry":"GB"}}}</script>`
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || !strings.Contains(jobs[0].Location, "London") || strings.Contains(jobs[0].Location, "Dhaka") {
		t.Fatalf("HTML overrode structured address: %+v %v", jobs, err)
	}
}

func TestCareerStructuredRoleAnchorsKeepDistinctIdentity(t *testing.T) {
	e := CompanyEntry{Company: "Employer", Board: "https://example.test/careers"}
	f := careerFixture{e.Board: `<script type="application/ld+json">[
 {"@type":"JobPosting","title":"Frontend Engineer","description":"Build accessible interfaces","url":"https://example.test/careers?utm_source=feed#frontend"},
 {"@type":"JobPosting","title":"Backend Engineer","description":"Build reliable services","url":"#backend"},
 {"@type":"JobPosting","title":"Frontend Engineer","description":"Build accessible interfaces","url":"#frontend"}
 ]</script>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("collapsed role anchors: %+v %v", jobs, err)
	}
	if jobs[0].URL != e.Board+"#frontend" || jobs[1].URL != e.Board+"#backend" || jobs[0].ExternalID == jobs[1].ExternalID {
		t.Fatalf("wrong role identities: %+v", jobs)
	}
	first := jobs[0].ExternalID
	f[e.Board] = strings.ReplaceAll(f[e.Board], "Frontend Engineer", "Senior Frontend Engineer")
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 2 || jobs[0].ExternalID != first {
		t.Fatalf("role edit changed identity: %+v %v", jobs, err)
	}
	if board, err := CareerPageURL(e.Board + "#frontend"); err != nil || board != e.Board {
		t.Fatalf("board identity must stay anchor-free: %s %v", board, err)
	}
	f[e.Board] = `<script type="application/ld+json">{"@type":"JobPosting","title":"Engineer","description":"Build products","url":"https://other.test/careers#role"}</script>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("anchor bypassed detail host restriction")
	}
}

func TestCareerHTMLRetainsMatchingStructuredMetadata(t *testing.T) {
	cfg := &CareerPageConfig{Links: "a.job", Title: "h1", Body: "article", StructuredMetadata: true, Location: ".location", Deadline: ".deadline", DeadlineFormat: "english_date"}
	e := CompanyEntry{Company: "Board label", Board: "https://example.test/careers", CareerPage: cfg}
	raw := `<h1>Finance, HR &amp; Administration</h1><article>Complete responsibilities, qualifications and application instructions</article><p class="location">Dhaka</p><p class="deadline">31 December 2035</p><script type="application/ld+json">{"@type":"JobPosting","title":"Finance, HR &amp; Administration","description":"Short summary","datePosted":"2021-12-15T08:09:48Z","validThrough":"2020-01-01","hiringOrganization":{"name":"Published employer"},"employmentType":"FULL_TIME"}</script>`
	f := careerFixture{e.Board: `<a class="job" href="/role">Role</a>`, "https://example.test/role": raw}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.Title != "Finance, HR & Administration" || strings.TrimSpace(j.Description) != "Complete responsibilities, qualifications and application instructions" || j.Company != "Published employer" || j.PostedAt == nil || j.PostedAt.Year() != 2021 || j.Location != "Dhaka" || j.EmploymentType != "full_time" || !j.Removed || j.ApplicationDeadline == nil || j.ApplicationDeadline.Year() != 2020 {
		t.Fatalf("lost structured metadata or revived expired role: %+v", j)
	}
	cfg.DeadlineOptional = true
	f["https://example.test/role"] = strings.ReplaceAll(raw, `<p class="deadline">31 December 2035</p>`, "")
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || !jobs[0].Removed || jobs[0].ApplicationDeadline == nil {
		t.Fatalf("optional HTML deadline discarded structured expiry: %+v %v", jobs, err)
	}
	cfg.Deadline = ""
	cfg.DeadlineOptional = false
	cfg.DeadlineFormat = ""
	for _, bad := range []string{strings.ReplaceAll(raw, `"title":"Finance, HR &amp; Administration"`, `"title":"Another job"`), `<h1>Role</h1><article>Full details</article>`, raw + `<script type="application/ld+json">{"@type":"JobPosting","title":"Other","description":"Other"}</script>`} {
		f["https://example.test/role"] = bad
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
			t.Fatal("accepted missing, ambiguous or unrelated metadata")
		}
	}
	for _, bad := range []CareerPageConfig{{StructuredMetadata: true}, {StructuredMetadata: true, Links: "a.job", Body: "article", Posted: "time"}} {
		if bad.Validate() == nil {
			t.Fatal("invalid structured metadata configuration")
		}
	}
}

func TestCareerReviewedCompanyLabelDisambiguatesWithoutChangingRoles(t *testing.T) {
	e := CompanyEntry{Company: "Doodle Inc. (thedoodleinc.com)", Board: "https://example.test/careers", CareerPage: &CareerPageConfig{ReviewedCompany: true}}
	f := careerFixture{e.Board: `<script type="application/ld+json">{"@type":"JobPosting","title":"Engineer","description":"Complete published role","url":"#engineer","hiringOrganization":{"name":"Doodle Inc."},"jobLocation":{"address":{"addressLocality":"Berlin","addressCountry":"DE"}},"datePosted":"2021-12-15"}</script>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Company != e.Company || len(jobs[0].Countries) != 1 || jobs[0].Countries[0] != "de" || jobs[0].PostedAt == nil || jobs[0].PostedAt.Year() != 2021 {
		t.Fatalf("qualified company changed source facts: %+v %v", jobs, err)
	}
	id := jobs[0].ExternalID
	e.CareerPage.ReviewedCompany = false
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), e)
	if err != nil || len(jobs) != 1 || jobs[0].Company != "Doodle Inc." || jobs[0].ExternalID != id {
		t.Fatalf("unconfigured employer/role changed: %+v %v", jobs, err)
	}
	e.Company = ""
	e.CareerPage.ReviewedCompany = true
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("empty reviewed label accepted")
	}
}

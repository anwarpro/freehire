package sources

import (
	"context"
	"strings"
	"testing"
)

func careerTemplatePosting(company, title string) string {
	return `<script type="application/ld+json">{"@type":"JobPosting","title":"` + title + `","description":"` + strings.Repeat("Develop software and review code in a collaborative engineering team. ", 10) + `","hiringOrganization":{"name":"` + company + `"},"jobLocation":{"address":{"addressLocality":"Dhaka","addressCountry":"BD"}},"datePosted":"2025-01-01T09:00:00Z","validThrough":"2035-01-01"}</script>`
}
func TestStructuredCareerTemplatesReadObservedURLFamilies(t *testing.T) {
	for _, family := range []string{"job", "jobs", "career", "careers", "vacancies", "vacancy", "roles", "positions", "openings", "job-openings"} {
		t.Run(family, func(t *testing.T) {
			base := "https://example.test/" + family + "/"
			u := base + "engineer"
			f := careerFixture{base: `<h1>Careers</h1><a href="` + u + `">Engineer</a>`, u: careerTemplatePosting("Acme", "Software Engineer")}
			jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base})
			if err != nil || len(jobs) != 1 {
				t.Fatalf("%+v %v", jobs, err)
			}
			j := jobs[0]
			if j.ExternalID != careerIdentity(u) || j.URL != u || j.PostedAt == nil || j.ApplicationDeadline == nil || len(j.Countries) != 1 || j.Countries[0] != "bd" {
				t.Fatalf("lost source facts: %+v", j)
			}
		})
	}
}
func TestStructuredCareerTemplateFollowsExplicitNextAndFailsPartialPage(t *testing.T) {
	base := "https://example.test/careers/"
	f := careerFixture{base: `<a href="/careers/a">A</a><a rel="next" href="?page=2">Next</a>`, base + "?page=2": `<a href="/careers/b">B</a>`, base + "a": careerTemplatePosting("Acme", "Software Engineer"), base + "b": careerTemplatePosting("Acme", "QA Engineer")}
	e := CompanyEntry{Company: "Acme", Board: base}
	if jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err != nil || len(jobs) != 2 {
		t.Fatalf("%+v %v", jobs, err)
	}
	delete(f, base+"?page=2")
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("partial pagination accepted")
	}
	f[base+"?page=2"] = `<a rel="next" href="/careers/">Next</a>`
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), e); err == nil {
		t.Fatal("pagination loop accepted")
	}
}
func TestStructuredTemplateDoesNotCallAnUnreadableRoleAnEmptyFeed(t *testing.T) {
	base := "https://example.test/careers/"
	f := careerFixture{base: `<a href="/careers/a">A</a><a href="/careers/b">B</a>`, base + "a": careerTemplatePosting("Acme", "Software Engineer"), base + "b": `<h1>Access denied</h1>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base})
	if err != nil || len(jobs) != 2 || !jobs[1].Unreadable {
		t.Fatalf("partial details hidden: %+v %v", jobs, err)
	}
}
func TestWordPressCareerTemplateAccountsForExplicitExpiredCards(t *testing.T) {
	base := "https://example.test/career/"
	f := careerFixture{base: `<div class="awsm-job-listings" data-listings="10"><div class="awsm-job-listing-item"><h2 class="awsm-job-post-title"><a href="/jobs/engineer">Software Engineer</a></h2><a class="awsm-job-more" href="/jobs/engineer">More</a></div><div class="awsm-job-listing-item awsm-job-expired-item"><a class="awsm-job-item" href="/?post_type=awsm_job_openings&amp;p=2"><h2 class="awsm-job-post-title">Old Engineer</h2></a></div></div>`, "https://example.test/jobs/engineer": careerTemplatePosting("Acme", "Software Engineer")}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base})
	if err != nil || len(jobs) != 2 || jobs[0].Removed || !jobs[1].Removed || jobs[1].Title != "Old Engineer" || jobs[1].ApplicationDeadline != nil {
		t.Fatalf("card inventory/facts lost: %+v %v", jobs, err)
	}
}
func TestWordPressAndDynamicTemplateCapsFailClosed(t *testing.T) {
	base := "https://example.test/careers/"
	for _, page := range []string{`<div class="awsm-job-listings" data-listings="1"><div class="awsm-job-listing-item"><a class="awsm-job-item" href="/jobs/a">A</a></div></div>`, `<div class="awsm-job-listings"><div class="awsm-job-listing-item"><a class="awsm-job-item" href="/jobs/a">A</a></div></div>`, `<div class="awsm-job-listings" data-listings="10"><div class="awsm-job-listing-item">A</div></div>`, `<a href="/careers/a">A</a><button class="load-more">More</button>`} {
		f := careerFixture{base: page, base + "a": careerTemplatePosting("Acme", "Software Engineer")}
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base}); err == nil {
			t.Fatal("partial template accepted", page)
		}
	}
}

func TestCareerSelectorGroupsValidateAndCollectBothBranches(t *testing.T) {
	cfg := CareerPageConfig{Links: "a.job,a.role", Body: "article,.description"}
	if err := cfg.Validate(); err != nil {
		t.Fatal("valid selector group rejected", err)
	}
	base := "https://example.test/careers/"
	f := careerFixture{base: `<a class="job" href="/job/a">A</a><a class="role" href="/job/b">B</a>`, "https://example.test/job/a": `<h1>A</h1><article>First full description</article>`, "https://example.test/job/b": `<h1>B</h1><div class="description">Second full description</div>`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base, CareerPage: &cfg})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("selector alternatives were silently dropped: %+v %v", jobs, err)
	}
	cfg.Links = "a.job,[broken"
	if cfg.Validate() == nil {
		t.Fatal("invalid branch in selector group accepted")
	}
}

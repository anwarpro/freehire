package companycareer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
	"golang.org/x/net/html"
)

type discoveryPages map[string]string

func (p discoveryPages) GetHTMLResolved(_ context.Context, u string) (*html.Node, string, error) {
	s, ok := p[u]
	if !ok {
		return nil, u, errors.New("unavailable")
	}
	doc, err := html.Parse(strings.NewReader(s))
	return doc, u, err
}
func fullDiscoveryJob() sources.Job {
	return sources.Job{ExternalID: "role1", Title: "Software Engineer", Company: "Acme", URL: "https://acme.example/careers/engineer", Location: "Dhaka, Bangladesh", Description: strings.Repeat("Develop software applications using Go and PostgreSQL. Collaborate with engineers and review code. ", 12)}
}
func fixtureDiscoverer(p discoveryPages, jobs []sources.Job) *Discoverer {
	return &Discoverer{HTTP: p, Service: &Service{Registry: map[string]sources.Source{"careerpage": fixtureSource{jobs: jobs}}}}
}
func TestDiscoveryApprovesObservedCompleteFeedAndRetainsUnknownDates(t *testing.T) {
	p := discoveryPages{"https://acme.example/": "<title>Acme — Home</title><a href='/careers'>Careers</a>", "https://acme.example/careers": "<h1>Careers at Acme</h1><a href='/careers/engineer'>Engineer</a>"}
	p["https://acme.example/careers/engineer"] = "<title>Acme Software Engineer</title>Complete role"
	job := fullDiscoveryJob()
	e, preview, reason := fixtureDiscoverer(p, []sources.Job{job}).Discover(context.Background(), "Acme", []string{"https://acme.example/"})
	if reason != "" || e.Input == nil || e.Input.URL != "https://acme.example/careers" || preview.Active != 1 {
		t.Fatalf("unexpected result: %+v %+v %s", e, preview, reason)
	}
	if job.PostedAt != nil || job.ApplicationDeadline != nil {
		t.Fatal("unknown dates changed")
	}
}
func TestDiscoveryLeavesAmbiguousAndIncompletePagesForReview(t *testing.T) {
	pages := discoveryPages{"https://acme.example/careers": "<title>Acme Careers</title><a href='/careers/engineer'>Engineer</a>"}
	for _, tc := range []struct {
		name   string
		inputs []string
		jobs   []sources.Job
		page   string
		want   string
	}{
		{"conflicting sites", []string{"https://acme.example/", "https://other.example/"}, nil, "", "missing_or_conflicting_websites"},
		{"social only", []string{"https://linkedin.com/company/acme"}, nil, "", "missing_or_conflicting_websites"},
		{"empty", []string{"https://acme.example/careers"}, nil, "", "empty_template_needs_review"},
		{"foreign employer", []string{"https://acme.example/careers"}, []sources.Job{func() sources.Job { j := fullDiscoveryJob(); j.Company = "Other"; return j }()}, "", "role_employer_mismatch"},
		{"partial inventory", []string{"https://acme.example/careers"}, []sources.Job{fullDiscoveryJob()}, "<title>Acme Careers</title><a href='/careers/engineer'>One</a><a href='/careers/missing'>Two</a>", "inventory_links_need_review"},
		{"unbranded", []string{"https://acme.example/careers"}, []sources.Job{fullDiscoveryJob()}, "<title>Unrelated company</title>", "employer_identity_needs_review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := discoveryPages{}
			for k, v := range pages {
				p[k] = v
			}
			if tc.page != "" {
				p["https://acme.example/careers"] = tc.page
			}
			_, _, reason := fixtureDiscoverer(p, tc.jobs).Discover(context.Background(), "Acme", tc.inputs)
			if reason != tc.want {
				t.Fatalf("got %s want %s", reason, tc.want)
			}
		})
	}
}
func TestAutomaticRoleChecksRejectSummaryUnclassifiedAndFutureDate(t *testing.T) {
	now := time.Now()
	for _, modify := range []func(*sources.Job){func(j *sources.Job) { j.Description = "Short summary" }, func(j *sources.Job) { j.Title = "Unrecognizable opportunity"; j.Category = "" }, func(j *sources.Job) { future := now.Add(48 * time.Hour); j.PostedAt = &future }} {
		j := fullDiscoveryJob()
		modify(&j)
		if reason := automaticJobChecks("Acme", []sources.Job{j}, now); reason == "" {
			t.Fatal("unsafe role was approved")
		}
	}
}

func TestAutomaticDiscoveryRequiresStableUniquePostingIdentities(t *testing.T) {
	now := time.Now()
	job := fullDiscoveryJob()
	if reason := automaticJobChecks("Acme", []sources.Job{job, job}, now); reason != "missing_or_duplicate_posting_identity" {
		t.Fatal("duplicate posting accepted", reason)
	}
	job.ExternalID = ""
	if reason := automaticJobChecks("Acme", []sources.Job{job}, now); reason != "missing_or_duplicate_posting_identity" {
		t.Fatal("empty identity accepted", reason)
	}
	job = fullDiscoveryJob()
	job.URL = "http://acme.example/careers/engineer"
	if reason := automaticJobChecks("Acme", []sources.Job{job}, now); reason != "invalid_posting_url" {
		t.Fatal("unverified posting URL accepted", reason)
	}
}
func TestNativeDiscoveryRedirectCannotChangeTenantOrRegion(t *testing.T) {
	if !nativeIdentityMatches("https://acme.easy.jobs/", "https://acme.easy.jobs/software-engineer") {
		t.Fatal("same tenant redirect refused")
	}
	for _, target := range []string{"https://other.easy.jobs/", "https://acme.example/careers", "https://jobs.lever.co/other"} {
		if nativeIdentityMatches("https://acme.easy.jobs/", target) {
			t.Fatal("different tenant accepted", target)
		}
	}
	if nativeIdentityMatches("https://jobs.eu.lever.co/acme", "https://jobs.lever.co/acme") {
		t.Fatal("regional redirect accepted")
	}
}

func TestAutomaticDiscoveryDoesNotEnableASinglePostingAsACompanyFeed(t *testing.T) {
	pages := discoveryPages{"https://acme.example/careers/engineer": "<title>Acme Software Engineer</title>Complete job detail"}
	evidence, _, reason := fixtureDiscoverer(pages, []sources.Job{fullDiscoveryJob()}).Discover(context.Background(), "Acme", []string{"https://acme.example/careers/engineer"})
	if reason != "posting_detail_is_not_company_listing" || evidence.Input != nil {
		t.Fatal("single posting became a company feed", reason, evidence)
	}
	if discoveryListing("https://acme.example/career.php?id=123") {
		t.Fatal("filtered/detail query became a full board")
	}
}

func TestGenericFeedCannotHideClosedRolesWithoutDetailLinks(t *testing.T) {
	page := `<h2>Current Openings</h2><div><h3>Software Engineer</h3><span>Now Closed</span></div><div><h3>QA Engineer</h3><span>Now Closed</span></div><div><h3>Product Designer</h3><span>Now Closed</span></div>`
	doc, _ := html.Parse(strings.NewReader(page))
	job := fullDiscoveryJob()
	job.Removed = true
	if reason := listingInventoryProblem(doc, "https://acme.example/careers", []sources.Job{job}); reason != "listing_action_count_exceeds_feed" {
		t.Fatal("partial closed inventory accepted", reason)
	}
	jobs := []sources.Job{job, job, job}
	jobs[1].ExternalID = "qa"
	jobs[1].URL = "https://acme.example/careers/qa"
	jobs[1].Title = "QA Engineer"
	jobs[2].ExternalID = "design"
	jobs[2].URL = "https://acme.example/careers/design"
	jobs[2].Title = "Product Designer"
	if reason := listingInventoryProblem(doc, "https://acme.example/careers", jobs); reason != "" {
		t.Fatal("complete closed inventory refused", reason)
	}
}
func TestGenericInventoryRequiresVisibleProofAndIgnoresHiddenPlaceholders(t *testing.T) {
	job := fullDiscoveryJob()
	doc, _ := html.Parse(strings.NewReader(`<h1>Acme careers</h1>`))
	if reason := listingInventoryProblem(doc, "https://acme.example/careers", []sources.Job{job}); reason != "unproven_listing_inventory" {
		t.Fatal("unproven schema-only list accepted", reason)
	}
	doc, _ = html.Parse(strings.NewReader(`<a href='/careers/engineer'>Software Engineer</a><div hidden><h3>Unrelated placeholder</h3><span>Now Closed</span></div>`))
	if reason := listingInventoryProblem(doc, "https://acme.example/careers", []sources.Job{job}); reason != "" {
		t.Fatal("hidden placeholder affected verified links", reason)
	}
}

func (p discoveryPages) GetHTML(ctx context.Context, u string) (*html.Node, error) {
	doc, _, err := p.GetHTMLResolved(ctx, u)
	return doc, err
}

type redirectedDiscoveryPages struct {
	discoveryPages
	aliases map[string]string
}

func (p redirectedDiscoveryPages) GetHTMLResolved(ctx context.Context, u string) (*html.Node, string, error) {
	final := u
	if v, ok := p.aliases[u]; ok {
		final = v
	}
	doc, _, err := p.discoveryPages.GetHTMLResolved(ctx, final)
	return doc, final, err
}
func TestDiscoveryUsesObservedRedirectWithoutCreatingTwoCompanyBoards(t *testing.T) {
	job := fullDiscoveryJob()
	p := redirectedDiscoveryPages{discoveryPages: discoveryPages{"https://acme.example/": `<title>Acme</title><a href="/careers">Careers</a>`, "https://acme.example/careers/": `<title>Acme Careers</title><a href="/careers">Careers</a><a href="/careers/engineer">Engineer</a>`, job.URL: `<h1>Software Engineer</h1>`}, aliases: map[string]string{"https://acme.example/careers": "https://acme.example/careers/"}}
	d := &Discoverer{HTTP: p, Service: &Service{Registry: map[string]sources.Source{"careerpage": fixtureSource{jobs: []sources.Job{job}}}}}
	e, _, reason := d.Discover(context.Background(), "Acme", []string{"https://acme.example/"})
	if reason != "" || e.Input == nil || e.Input.URL != "https://acme.example/careers/" {
		t.Fatalf("duplicate redirect target or wrong canonical board: %+v %s", e, reason)
	}
}
func TestDiscoveryRetainsListingFailureInsteadOfLastDetailURLReason(t *testing.T) {
	pages := discoveryPages{"https://acme.example/careers": `<title>Acme careers</title><a href="/careers/engineer">Engineer</a>`, "https://acme.example/careers/engineer": `<h1>Engineer</h1>`}
	_, _, reason := fixtureDiscoverer(pages, nil).Discover(context.Background(), "Acme", []string{"https://acme.example/careers"})
	if reason != "empty_template_needs_review" {
		t.Fatal("listing diagnosis overwritten by a detail skip", reason)
	}
	if !discoveryListing("https://acme.example/job-openings/") || discoveryListing("https://acme.example/job-openings/engineer") {
		t.Fatal("WordPress listing/detail scope not distinguished")
	}
}

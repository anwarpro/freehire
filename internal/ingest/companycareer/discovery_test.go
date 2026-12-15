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

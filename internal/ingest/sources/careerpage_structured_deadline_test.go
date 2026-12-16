package sources

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStructuredCareerNumericDeadlineRequiresOneCalendarDate(t *testing.T) {
	for _, raw := range []string{"16-12-2035", "12-16-2035", " 2035-12-16 "} {
		at := careerDeadline(raw)
		if at == nil || at.Format(time.RFC3339) != "2035-12-17T00:00:00Z" {
			t.Fatalf("%q: %v", raw, at)
		}
	}
	if at := careerDeadline("05-05-2035"); at == nil || at.Month() != time.May || at.Day() != 6 {
		t.Fatal("equal day/month rejected", at)
	}
	for _, raw := range []string{"01-02-2035", "32-12-2035", "invalid", "2035-13-10"} {
		if careerDeadline(raw) != nil {
			t.Fatal("ambiguous or invalid date interpreted", raw)
		}
		node := json.RawMessage(`{"@type":"JobPosting","title":"Engineer","description":"Complete role","validThrough":"` + raw + `"}`)
		if _, err := careerLD(node, CompanyEntry{Company: "Acme"}, "https://example.test/jobs/a", ""); err == nil {
			t.Fatal("stated but unreadable expiry became unknown", raw)
		}
	}
}
func TestStructuredCareerCannotPublishAPartialInvalidDeadlineInventory(t *testing.T) {
	base := "https://example.test/careers/"
	good := careerTemplatePosting("Acme", "Software Engineer")
	bad := strings.Replace(good, "2035-01-01", "01-02-2035", 1)
	f := careerFixture{base: good + bad}
	if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base}); err == nil {
		t.Fatal("invalid inline role was silently accepted")
	}
	f = careerFixture{base: `<a href="/jobs/a">A</a><a href="/jobs/b">B</a>`, "https://example.test/jobs/a": good, "https://example.test/jobs/b": bad}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), CompanyEntry{Company: "Acme", Board: base})
	if err != nil || len(jobs) != 2 || !jobs[1].Unreadable {
		t.Fatalf("invalid detail deadline did not fence full-feed approval: %+v %v", jobs, err)
	}
}

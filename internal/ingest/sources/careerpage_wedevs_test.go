package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type weDevsFixture struct {
	careerFixture
	payload string
	apiErr  bool
}

func (f weDevsFixture) GetJSON(_ context.Context, raw string, out any) error {
	if raw != weDevsRecruitmentURL || f.apiErr {
		return fmt.Errorf("feed unavailable")
	}
	return json.Unmarshal([]byte(f.payload), out)
}
func weDevsEntry() CompanyEntry {
	return CompanyEntry{Company: "weDevs", Board: weDevsCareerURL, CareerPage: &CareerPageConfig{Links: `[data-openings-list] a[href^="https://lounge.wedevs.com/job/"]`, Title: "h1", Body: ".erp-recruitment-description", DetailHosts: []string{"lounge.wedevs.com"}}}
}
func weDevsPages() careerFixture {
	return careerFixture{weDevsCareerURL: `<main data-openings><div data-openings-list></div></main><script>const day=864e5;const hidden=t=>t+90*day<=Date.now();const test=/test|testing|dummy|sample|demo/;fetch("` + weDevsRecruitmentURL + `")</script>`, "https://lounge.wedevs.com/job/engineer/": `<h1>Software Engineer</h1><div class="erp-recruitment-description"><p>` + strings.Repeat("Develop software and review code with the engineering team. ", 10) + `</p></div>`}
}

const weDevsValidRow = `{"id":"42","title":"Software Engineer","status":"publish","guid":"https://lounge.wedevs.com/job/engineer/","publish_date":"2025-01-01T09:00:00Z","expire_date":"2035-12-31","employment_type":"permanent","location":"Remote","remote_job":true}`

func TestWeDevsPublicFeedKeepsExistingPostingIdentityAndFacts(t *testing.T) {
	f := weDevsFixture{careerFixture: weDevsPages(), payload: `{"jobs":[` + weDevsValidRow + `]}`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry())
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	j := jobs[0]
	if j.ExternalID != careerIdentity(j.URL) || j.Company != "weDevs" || j.Location != "Remote" || len(j.Countries) != 0 || j.EmploymentType != "full_time" || !j.Remote || j.PostedAt == nil || j.PostedAt.Format(time.RFC3339) != "2025-01-01T09:00:00Z" || j.ApplicationDeadline.Format(time.RFC3339) != "2036-01-01T00:00:00Z" {
		t.Fatalf("lost source facts: %+v", j)
	}
	f.payload = strings.Replace(f.payload, "2025-01-01T09:00:00Z", "2025-01-01 09:00:00", 1)
	jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry())
	if err != nil || jobs[0].PostedAt != nil {
		t.Fatal("unqualified local timestamp acquired an invented timezone", err)
	}
}
func TestWeDevsVerifiedEmptyFollowsPublishedSitePolicy(t *testing.T) {
	f := weDevsFixture{careerFixture: weDevsPages(), payload: `{"jobs":[{"id":"1","title":"Test Job","status":"publish","guid":"https://lounge.wedevs.com/job/test-job/"},{"id":"2","title":"Old Engineer","status":"publish","guid":"https://lounge.wedevs.com/job/old/","publish_date":"2019-01-01 12:00:00"},{"id":"3","title":"Expired Role","status":"publish","guid":"https://lounge.wedevs.com/job/expired/","expire_date":"2020-01-01"}]}`}
	jobs, err := NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry())
	if err != nil || len(jobs) != 0 {
		t.Fatalf("site-hidden roles became current vacancies: %+v %v", jobs, err)
	}
	f.payload = `{"jobs":[]}`
	if jobs, err = NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry()); err != nil || len(jobs) != 0 {
		t.Fatal("valid empty inventory refused", err)
	}
}
func TestWeDevsFailsClosedOnPartialChangedOrUnreadableFeeds(t *testing.T) {
	for _, payload := range []string{`{}`, `{"jobs":null}`, `{"jobs":[` + weDevsValidRow + `,` + weDevsValidRow + `]}`, strings.Replace(`{"jobs":[`+weDevsValidRow+`]}`, "lounge.wedevs.com", "unrelated.example", 1), strings.Replace(`{"jobs":[`+weDevsValidRow+`]}`, "2035-12-31", "invalid", 1), strings.Replace(`{"jobs":[`+weDevsValidRow+`]}`, "publish\"", "draft\"", 1), `{"jobs":[` + strings.TrimSuffix(strings.Repeat(weDevsValidRow+",", 100), ",") + `]}`} {
		f := weDevsFixture{careerFixture: weDevsPages(), payload: payload}
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry()); err == nil {
			t.Fatal("unsafe inventory accepted", payload[:min(100, len(payload))])
		}
	}
	for _, change := range []func(*weDevsFixture){func(f *weDevsFixture) {
		f.careerFixture[weDevsCareerURL] = strings.Replace(f.careerFixture[weDevsCareerURL], "90*", "180*", 1)
	}, func(f *weDevsFixture) { f.apiErr = true }, func(f *weDevsFixture) { f.careerFixture[weDevsCareerURL] = `<title>Challenge</title>` }, func(f *weDevsFixture) { delete(f.careerFixture, "https://lounge.wedevs.com/job/engineer/") }, func(f *weDevsFixture) {
		f.careerFixture["https://lounge.wedevs.com/job/engineer/"] = `<h1>Different Role</h1><div class="erp-recruitment-description">Unrelated description</div>`
	}} {
		f := weDevsFixture{careerFixture: weDevsPages(), payload: `{"jobs":[` + weDevsValidRow + `]}`}
		change(&f)
		if _, err := NewCompanyCareerPage(f).Fetch(context.Background(), weDevsEntry()); err == nil {
			t.Fatal("changed/partial source accepted")
		}
	}
}
func TestWeDevsDateOnlyExpiryAndNinetyDayVisibilityBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		row  weDevsOpening
		want bool
	}{{weDevsOpening{Title: "Engineer", Expires: "2026-12-16"}, true}, {weDevsOpening{Title: "Engineer", Expires: "2026-12-15"}, false}, {weDevsOpening{Title: "Engineer", Published: "2026-09-17"}, false}, {weDevsOpening{Title: "Engineer", Published: "2026-09-18"}, true}, {weDevsOpening{Title: "Engineer"}, true}} {
		got, _, err := weDevsVisible(tc.row, now)
		if err != nil || got != tc.want {
			t.Fatalf("%+v got=%v err=%v", tc.row, got, err)
		}
	}
}

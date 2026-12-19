package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const atbTestPosting = `{"post_id":123,"job_title":"Backend Developer","new_slug":"backend-developer-example-123","job_status":"published","job_description":"<p>Build Go APIs.</p><script>bad()</script>","job_requirement":"<p>SQL required.</p>","post_date":"2026-12-15 16:49:20","job_deadline":"2027-01-15","employer":{"employer_name":"Example Ltd"},"district":{"name":"Dhaka"},"job_type":{"name":"Full time"},"job_location_type":{"name":"On Site"},"minimum_experience":1}`

type atbTestGetter struct {
	pages []string
	calls int
	fail  int
}

func (f *atbTestGetter) GetJSON(_ context.Context, _ string, v any) error {
	f.calls++
	if f.fail == f.calls {
		return fmt.Errorf("access refused")
	}
	if f.calls > len(f.pages) {
		return fmt.Errorf("unexpected page")
	}
	return json.Unmarshal([]byte(f.pages[f.calls-1]), v)
}
func TestATBJobFieldParity(t *testing.T) {
	var row atbPosting
	if err := json.Unmarshal([]byte(atbTestPosting), &row); err != nil {
		t.Fatal(err)
	}
	j, err := row.job()
	if err != nil {
		t.Fatal(err)
	}
	if j.ExternalID != "123" || j.URL != "https://www.atb-jobs.com/jobs/backend-developer-example-123" || j.Title != "Backend Developer" || j.Company != "Example Ltd" || j.Location != "Dhaka, Bangladesh" || !strings.Contains(j.Description, "SQL required.") || strings.Contains(j.Description, "<script") || j.WorkMode != "onsite" || j.Remote || j.EmploymentType != "full_time" || j.PostedAt == nil || j.ApplicationDeadline == nil || j.ApplicationDeadline.UTC().Format("2006-01-02T15:04:05") != "2027-01-15T17:59:59" {
		t.Fatalf("parity mismatch: %+v", j)
	}
	row.Employer.Name = ""
	if _, err := row.job(); err == nil {
		t.Fatal("missing employer accepted")
	}
}
func TestATBPaginationCoverageAndFailure(t *testing.T) {
	second := strings.ReplaceAll(atbTestPosting, "123", "124")
	tests := []struct {
		name    string
		pages   []string
		fail    int
		wantErr bool
		want    int
	}{
		{"complete", []string{`{"total":2,"data":[` + atbTestPosting + `]}`, `{"total":2,"data":[` + second + `]}`}, 0, false, 2},
		{"changing total", []string{`{"total":2,"data":[` + atbTestPosting + `]}`, `{"total":3,"data":[` + second + `]}`}, 0, true, 0},
		{"duplicate", []string{`{"total":2,"data":[` + atbTestPosting + `]}`, `{"total":2,"data":[` + atbTestPosting + `]}`}, 0, true, 0},
		{"partial refusal", []string{`{"total":2,"data":[` + atbTestPosting + `]}`}, 2, true, 0},
		{"error body", []string{`{"error":"access denied"}`}, 0, true, 0},
		{"verified empty", []string{`{"total":0,"data":[]}`}, 0, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &atbTestGetter{pages: tt.pages, fail: tt.fail}
			jobs, err := NewATBJobs(f).Fetch(context.Background(), CompanyEntry{})
			if (err != nil) != tt.wantErr || len(jobs) != tt.want {
				t.Fatalf("jobs=%v err=%v", jobs, err)
			}
		})
	}
}

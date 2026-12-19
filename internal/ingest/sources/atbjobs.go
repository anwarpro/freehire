package sources

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/platform/htmltext"
)

// atbJobs reads the same public search index as atb-jobs.com's job search.
// Every listing row carries the body and separate requirements; no detail request is needed.
type atbJobs struct{ http JSONGetter }

func NewATBJobs(c JSONGetter) Source { return atbJobs{http: c} }
func (atbJobs) Provider() string     { return "atbjobs" }
func (atbJobs) boardless()           {}
func (atbJobs) aggregator()          {}

// Do not close unseen jobs from a changing search snapshot.
func (atbJobs) selfClosing() {}

const atbSearchURL = "https://agioek7br1.execute-api.ap-southeast-1.amazonaws.com/api/search-v5?page="
const atbMaxPages = 20

type atbNamed struct {
	Name string `json:"name"`
}
type atbPosting struct {
	ID           int64  `json:"post_id"`
	Title        string `json:"job_title"`
	Slug         string `json:"new_slug"`
	Status       string `json:"job_status"`
	Description  string `json:"job_description"`
	Requirements string `json:"job_requirement"`
	Posted       string `json:"post_date"`
	Deadline     string `json:"job_deadline"`
	Employer     struct {
		Name string `json:"employer_name"`
	} `json:"employer"`
	District   atbNamed `json:"district"`
	Workplace  atbNamed `json:"job_location_type"`
	Type       atbNamed `json:"job_type"`
	Experience *int     `json:"minimum_experience"`
	Negotiable bool     `json:"negotiable"`
	SalaryMin  *int     `json:"minimum_salary"`
	SalaryMax  *int     `json:"maximum_salary"`
	Currency   atbNamed `json:"salary_currency"`
	Period     atbNamed `json:"salary_type"`
}

func (s atbJobs) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	jobs := []Job{}
	seen := map[int64]bool{}
	expected := -1
	for page := 1; page <= atbMaxPages; page++ {
		var response struct {
			Total *int         `json:"total"`
			Data  []atbPosting `json:"data"`
		}
		if err := s.http.GetJSON(ctx, atbSearchURL+strconv.Itoa(page), &response); err != nil {
			return nil, fmt.Errorf("atbjobs page %d: %w", page, err)
		}
		if response.Total == nil || *response.Total < 0 {
			return nil, fmt.Errorf("atbjobs: missing or invalid search total")
		}
		if expected < 0 {
			expected = *response.Total
		}
		if *response.Total != expected {
			return nil, fmt.Errorf("atbjobs: search changed during pagination; retry the complete crawl")
		}
		for _, p := range response.Data {
			if seen[p.ID] {
				return nil, fmt.Errorf("atbjobs: repeated job identity during pagination")
			}
			j, err := p.job()
			if err != nil {
				return nil, err
			}
			seen[p.ID] = true
			jobs = append(jobs, j)
		}
		if len(jobs) == expected {
			return jobs, nil
		}
		if len(jobs) > expected || len(response.Data) == 0 {
			return nil, fmt.Errorf("atbjobs: listing count does not match total (%d/%d)", len(jobs), expected)
		}
	}
	return nil, fmt.Errorf("atbjobs: exceeded %d search pages before reaching the declared total", atbMaxPages)
}
func (p atbPosting) job() (Job, error) {
	if p.ID <= 0 || strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.Employer.Name) == "" || strings.TrimSpace(p.District.Name) == "" || p.Status != "published" || p.Slug == "" || strings.ContainsAny(p.Slug, "/?#\\") {
		return Job{}, fmt.Errorf("atbjobs: invalid identity or incomplete posting")
	}
	body := sanitizeHTML(p.Description + "\n" + p.Requirements)
	if strings.TrimSpace(htmltext.ToText(body)) == "" {
		return Job{}, fmt.Errorf("atbjobs: missing job description")
	}
	j := Job{ExternalID: strconv.FormatInt(p.ID, 10), URL: "https://www.atb-jobs.com/jobs/" + url.PathEscape(p.Slug), Title: p.Title, Company: p.Employer.Name, Location: p.District.Name + ", Bangladesh", FallbackCountries: []string{"bd"}, Description: body, ExperienceYearsMin: p.Experience}
	switch strings.ToLower(p.Workplace.Name) {
	case "remote":
		j.Remote = true
		j.WorkMode = "remote"
	case "hybrid":
		j.WorkMode = "hybrid"
	case "on site", "onsite":
		j.WorkMode = "onsite"
	}
	switch strings.ToLower(p.Type.Name) {
	case "full time":
		j.EmploymentType = "full_time"
	case "part time":
		j.EmploymentType = "part_time"
	case "contractual", "contract":
		j.EmploymentType = "contract"
	case "internship":
		j.EmploymentType = "internship"
	}
	// The source publishes timezone-free Bangladesh timestamps. Preserve the calendar
	// date without inventing an absolute posting time; deadlines run to the end of the local day.
	if len(p.Posted) >= 10 {
		j.PostedAt = ParseDate(p.Posted[:10])
	}
	if deadline, err := time.ParseInLocation("2006-01-02", p.Deadline, time.FixedZone("Asia/Dhaka", 6*3600)); err == nil {
		end := deadline.AddDate(0, 0, 1).Add(-time.Nanosecond)
		j.ApplicationDeadline = &end
	}
	if !p.Negotiable && strings.EqualFold(p.Currency.Name, "Taka") && strings.EqualFold(p.Period.Name, "Monthly") {
		j.SalaryCurrency = "BDT"
		j.SalaryPeriod = "month"
		j.SalaryMin = p.SalaryMin
		j.SalaryMax = p.SalaryMax
	}
	return j, nil
}

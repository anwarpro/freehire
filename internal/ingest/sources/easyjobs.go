package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/location"
)

// easyJobs reads the same public /api/career endpoints as the hosted career UI.
// A board is one tenant DNS label, not a URL or the vendor's application host.
type easyJobs struct{ http JSONGetter }

func NewEasyJobs(c JSONGetter) Source { return easyJobs{http: c} }
func (easyJobs) Provider() string     { return "easyjobs" }
func (easyJobs) fullBoardListing()    {}

var easyJobsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var easyJobsSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,199}$`)

type easyJobsCompany struct {
	ID      int64           `json:"id"`
	Name    string          `json:"name"`
	Address easyJobsAddress `json:"address"`
}
type easyJobsAddress struct {
	City *struct {
		Name string `json:"name"`
	} `json:"city"`
	State *struct {
		Name string `json:"name"`
	} `json:"state"`
	Country *struct {
		Name string `json:"name"`
		Code string `json:"sort_name"`
	} `json:"country"`
}

func (a easyJobsAddress) facts() (string, []string) {
	parts := []string{}
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			parts = append(parts, s)
			seen[s] = true
		}
	}
	if a.City != nil {
		add(a.City.Name)
	}
	if a.State != nil {
		add(a.State.Name)
	}
	var countries []string
	if a.Country != nil {
		add(a.Country.Name)
		if code := location.NormalizeCountry(a.Country.Code); code != "" {
			countries = []string{code}
		}
	}
	return strings.Join(parts, ", "), countries
}

type easyJobsPost struct {
	ID               int64  `json:"id"`
	Title            string `json:"title"`
	Slug             string `json:"slug"`
	Requirements     string `json:"requirements"`
	Responsibilities string `json:"responsibilies"`
	Benefits         string `json:"benefits"`
	Expires          string `json:"expire_at"`
	JobType          string `json:"job_type"`
}
type easyJobsHome struct {
	Company easyJobsCompany `json:"company"`
	Jobs    json.RawMessage `json:"jobs"`
}
type easyJobsEnvelope[T any] struct {
	Status string `json:"status"`
	Data   T      `json:"data"`
}

func (s easyJobs) Fetch(ctx context.Context, e CompanyEntry) ([]Job, error) {
	tenant := strings.ToLower(e.Board)
	if !easyJobsLabel.MatchString(tenant) || tenant == "app" || tenant == "www" || tenant == "content" || tenant == "analytics" {
		return nil, fmt.Errorf("easyjobs: invalid tenant")
	}
	base := "https://" + tenant + ".easy.jobs"
	jobs := []Job{}
	seen := map[int64]bool{}
	total := -1
	last := 0
	companyID := int64(0)
	for page := 1; page <= 100; page++ {
		endpoint := base + "/api/career/home"
		if page > 1 {
			endpoint += "?page=" + strconv.Itoa(page)
		}
		var response easyJobsEnvelope[easyJobsHome]
		if err := s.http.GetJSON(ctx, endpoint, &response); err != nil {
			return nil, fmt.Errorf("easyjobs: listing: %w", err)
		}
		home := response.Data
		if response.Status != "SUCCESS" || home.Company.ID <= 0 || home.Company.Name == "" {
			return nil, fmt.Errorf("easyjobs: unverified listing response")
		}
		if companyID != 0 && companyID != home.Company.ID {
			return nil, fmt.Errorf("easyjobs: company changed during pagination")
		}
		companyID = home.Company.ID
		raw := bytes.TrimSpace(home.Jobs)
		var posts []easyJobsPost
		array := len(raw) > 0 && raw[0] == '['
		if array {
			if page != 1 {
				return nil, fmt.Errorf("easyjobs: pagination changed shape")
			}
			if err := json.Unmarshal(raw, &posts); err != nil {
				return nil, err
			}
			last = 1
			total = len(posts)
		} else {
			var pager struct {
				Data    []easyJobsPost `json:"data"`
				Current int            `json:"current_page"`
				Last    int            `json:"last_page"`
				Total   *int           `json:"total"`
			}
			if err := json.Unmarshal(raw, &pager); err != nil {
				return nil, fmt.Errorf("easyjobs: invalid pager: %w", err)
			}
			if pager.Data == nil || pager.Current != page || pager.Last < page || pager.Last > 100 || pager.Total == nil || *pager.Total < 0 {
				return nil, fmt.Errorf("easyjobs: incomplete pager")
			}
			if page > 1 && (last != pager.Last || total != *pager.Total) {
				return nil, fmt.Errorf("easyjobs: pagination totals changed")
			}
			last = pager.Last
			total = *pager.Total
			posts = pager.Data
			if page < last && len(posts) == 0 {
				return nil, fmt.Errorf("easyjobs: empty intermediate page")
			}
		}
		if total > 2000 {
			return nil, fmt.Errorf("easyjobs: posting cap exceeded")
		}
		for _, listed := range posts {
			if listed.ID <= 0 || listed.Title == "" || !easyJobsSlug.MatchString(listed.Slug) || seen[listed.ID] {
				return nil, fmt.Errorf("easyjobs: invalid or duplicate listing identity")
			}
			seen[listed.ID] = true
			var detail easyJobsEnvelope[struct {
				State   string          `json:"state"`
				Post    easyJobsPost    `json:"post"`
				Company easyJobsCompany `json:"company"`
				Address easyJobsAddress `json:"address"`
			}]
			if err := s.http.GetJSON(ctx, base+"/api/career/job/"+listed.Slug, &detail); err != nil {
				return nil, fmt.Errorf("easyjobs: detail: %w", err)
			}
			d := detail.Data
			p := d.Post
			if detail.Status != "SUCCESS" || d.Company.ID != companyID || p.ID != listed.ID || p.Slug != listed.Slug || p.Title == "" {
				return nil, fmt.Errorf("easyjobs: unverified detail identity")
			}
			removed := false
			switch d.State {
			case "published":
			case "expired", "closed":
				removed = true
			default:
				return nil, fmt.Errorf("easyjobs: unknown posting state")
			}
			description := sanitizeHTML(p.Requirements + "\n" + p.Responsibilities + "\n" + p.Benefits)
			if strings.TrimSpace(description) == "" {
				return nil, fmt.Errorf("easyjobs: empty detail description")
			}
			deadline := easyJobsDeadline(p.Expires, home.Company.Address)
			if p.Expires != "" && deadline == nil {
				return nil, fmt.Errorf("easyjobs: unreadable expiry")
			}
			if deadline != nil && !deadline.After(time.Now()) {
				removed = true
			}
			loc, countries := d.Address.facts()
			mode := ""
			switch p.JobType {
			case "on-site":
				mode = "onsite"
			case "remote":
				mode = "remote"
			case "hybrid":
				mode = "hybrid"
			}
			jobs = append(jobs, Job{ExternalID: strconv.FormatInt(p.ID, 10), URL: base + "/" + p.Slug, Title: p.Title, Company: home.Company.Name, Description: description, Location: loc, Countries: countries, WorkMode: mode, Remote: mode == "remote", ApplicationDeadline: deadline, Removed: removed})
		}
		if page == last {
			if len(seen) != total {
				return nil, fmt.Errorf("easyjobs: listing count mismatch")
			}
			return jobs, nil
		}
	}
	return nil, fmt.Errorf("easyjobs: pagination cap exceeded")
}

// The feed publishes calendar dates without a timezone. Use the employer's
// Bangladesh calendar when its structured address identifies Bangladesh; other
// employers retain the existing UTC date-only convention. Explicit offsets win.
func easyJobsDeadline(raw string, employer easyJobsAddress) *time.Time {
	if len(raw) == len("2006-01-02") && employer.Country != nil && strings.EqualFold(employer.Country.Code, "BD") {
		zone, err := time.LoadLocation("Asia/Dhaka")
		if err != nil {
			return nil
		}
		at, err := time.ParseInLocation("2006-01-02", raw, zone)
		if err != nil {
			return nil
		}
		at = at.AddDate(0, 0, 1)
		return &at
	}
	return careerDeadline(raw)
}

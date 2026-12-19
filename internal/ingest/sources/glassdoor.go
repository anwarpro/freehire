package sources

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type glassdoor struct{ api *ApifyTransport }

func NewGlassdoor() Source         { return glassdoor{api: newJobApifyTransport()} }
func (glassdoor) Provider() string { return "glassdoor" }
func (glassdoor) boardless()       {}
func (glassdoor) aggregator()      {}

// A bounded search never proves that an unseen posting has closed.
func (glassdoor) selfClosing()          {}
func (glassdoor) RunChargeUSD() float64 { return 0.10 }

type glassdoorRow struct {
	ID        string `json:"job_id"`
	Title     string `json:"job_title"`
	Company   string `json:"company_name"`
	URL       string `json:"job_url"`
	SEOURL    string `json:"job_seo_url"`
	HTML      string `json:"job_description_html"`
	Text      string `json:"job_description"`
	Published string `json:"job_posted_date"`
	Expired   bool   `json:"job_expired"`
	Location  struct {
		Display string `json:"unknown"`
		City    string `json:"city"`
		State   string `json:"state"`
		Country string `json:"country"`
	} `json:"job_location"`
}

func (s glassdoor) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	query, err := jobSearchSetting("GLASSDOOR_QUERY", "software engineer")
	if err != nil {
		return nil, err
	}
	location, err := jobSearchSetting("GLASSDOOR_LOCATION", "Remote")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []glassdoorRow
	input := map[string]any{"keyword": query, "location": location, "country": "https://www.glassdoor.com", "maxItems": 20, "scrapeDetails": true, "scrapeCompanyDetails": false, "salaryBenchmark": false, "postedWithinDays": "7", "proxy": map[string]any{"useApifyProxy": true}}
	if err := s.api.jobRows(ctx, "bebity~glassdoor-jobs-scraper", input, &rows); err != nil {
		return nil, fmt.Errorf("glassdoor: %w", err)
	}
	return parseGlassdoorRows(rows)
}
func parseGlassdoorRows(rows []glassdoorRow) ([]Job, error) {
	if len(rows) == 0 || len(rows) > 20 {
		return nil, fmt.Errorf("glassdoor: expected 1–20 jobs; empty or capped output needs inspection")
	}
	jobs := make([]Job, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		raw := r.SEOURL
		if raw == "" {
			raw = r.URL
		}
		if !glassdoorID.MatchString(r.ID) || !apifyJobHost(raw, "glassdoor.com") {
			return nil, fmt.Errorf("glassdoor: invalid source identity")
		}
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if r.Expired {
			jobs = append(jobs, Job{ExternalID: r.ID, URL: raw, Removed: true})
			continue
		}
		location := strings.TrimSpace(r.Location.Display)
		if location == "" {
			parts := []string{}
			for _, p := range []string{r.Location.City, r.Location.State, r.Location.Country} {
				if strings.TrimSpace(p) != "" {
					parts = append(parts, p)
				}
			}
			location = strings.Join(parts, ", ")
		}
		body := apifyJobBody(r.HTML, r.Text)
		if strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company) == "" || location == "" || body == "" {
			return nil, fmt.Errorf("glassdoor: incomplete job; description or employer/location missing")
		}
		posted := ParseRFC3339(r.Published)
		if posted == nil {
			posted = ParseDate(r.Published)
		}
		jobs = append(jobs, Job{ExternalID: r.ID, URL: raw, Title: r.Title, Company: r.Company, Location: location, Description: body, PostedAt: posted})
	}
	return jobs, nil
}

var glassdoorID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

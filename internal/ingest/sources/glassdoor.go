package sources

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type glassdoor struct{ api *ApifyTransport }

func NewGlassdoor() Source              { return glassdoor{api: newJobApifyTransport()} }
func (glassdoor) Provider() string      { return "glassdoor" }
func (glassdoor) boardless()            {}
func (glassdoor) aggregator()           {}
func (glassdoor) selfClosing()          {}
func (glassdoor) RunChargeUSD() float64 { return 0.10 }

type glassdoorRow struct {
	Status  string `json:"status"`
	ID      string `json:"jobId"`
	Title   string `json:"title"`
	Company struct {
		Name string `json:"name"`
	} `json:"company"`
	URL      string `json:"url"`
	ApplyURL string `json:"applyUrl"`
	HTML     string `json:"descriptionHtml"`
	Text     string `json:"description"`
	Location string `json:"location"`
}

var glassdoorID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

func (s glassdoor) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	query, err := jobSearchSetting("GLASSDOOR_QUERY", "software engineer")
	if err != nil {
		return nil, err
	}
	location, err := jobSearchSetting("GLASSDOOR_LOCATION", "United States")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []glassdoorRow
	input := map[string]any{"queries": query, "locations": location, "includeDescription": true, "datePosted": "7", "remoteOnly": true, "maxJobsPerSearch": 20, "maxTotalJobs": 20, "onlyNew": false, "salarySummary": false, "maxConcurrency": 1}
	if err := s.api.jobRows(ctx, "first-penguin~glassdoor-jobs-scraper", input, &rows); err != nil {
		return nil, fmt.Errorf("glassdoor: %w", err)
	}
	return parseGlassdoorRows(rows)
}
func parseGlassdoorRows(rows []glassdoorRow) ([]Job, error) {
	if len(rows) == 0 || len(rows) > 20 {
		return nil, fmt.Errorf("glassdoor: expected 1–20 full job rows; empty or capped output needs inspection")
	}
	jobs := make([]Job, 0, len(rows))
	seen := map[string]bool{}
	readable, unreadable := 0, 0
	for _, r := range rows {
		if r.Status != "ok" || !glassdoorID.MatchString(r.ID) {
			return nil, fmt.Errorf("glassdoor: invalid status or native job identity")
		}
		raw := r.URL
		if raw == "" {
			raw = r.ApplyURL
		}
		if !apifyJobHost(raw, "glassdoor.com") {
			return nil, fmt.Errorf("glassdoor: source-owned job link missing")
		}
		body := apifyJobBody(r.HTML, r.Text)
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company.Name) == "" || strings.TrimSpace(r.Location) == "" || body == "" {
			jobs = append(jobs, Job{ExternalID: r.ID, URL: "https://www.glassdoor.com/partner/jobListing.htm?jobListingId=" + r.ID, Unreadable: true})
			unreadable++
			continue
		}
		readable++
		// The source's partner URL carries this native id with tracking parameters.
		// Its stable form remains a Glassdoor job link, not a fabricated employer URL.
		jobs = append(jobs, Job{ExternalID: r.ID, URL: "https://www.glassdoor.com/partner/jobListing.htm?jobListingId=" + r.ID, Title: r.Title, Company: r.Company.Name, Location: r.Location, Description: body})
	}
	if readable == 0 && unreadable > 0 {
		return nil, fmt.Errorf("glassdoor: no complete jobs in the returned dataset")
	}
	return jobs, nil
}

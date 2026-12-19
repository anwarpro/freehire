package sources

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// googlejobs reads Google Jobs search, separately from Google's own careers adapter.
type googlejobs struct{ api *ApifyTransport }

func NewGoogleJobs() Source              { return googlejobs{api: newJobApifyTransport()} }
func (googlejobs) Provider() string      { return "googlejobs" }
func (googlejobs) boardless()            {}
func (googlejobs) aggregator()           {}
func (googlejobs) selfClosing()          {}
func (googlejobs) RunChargeUSD() float64 { return 0.10 }

type googleJobsRow struct {
	Title       string `json:"title"`
	Company     string `json:"companyName"`
	Location    string `json:"location"`
	Description string `json:"description"`
	Links       []struct {
		Link string `json:"link"`
	} `json:"applyLink"`
}

func (s googlejobs) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	query, err := jobSearchSetting("GOOGLE_JOBS_QUERY", "software engineer jobs in Bangladesh")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []googleJobsRow
	input := map[string]any{"queries": []string{query}, "countryCode": "bd", "languageCode": "en", "maxItems": 20, "endPage": 2, "csvFriendlyOutput": true, "includeUnfilteredResults": false, "proxy": map[string]any{"useApifyProxy": true}}
	if err := s.api.jobRows(ctx, "epctex~google-jobs-scraper", input, &rows); err != nil {
		return nil, fmt.Errorf("googlejobs: %w", err)
	}
	return parseGoogleJobsRows(rows)
}
func parseGoogleJobsRows(rows []googleJobsRow) ([]Job, error) {
	if len(rows) == 0 || len(rows) > 20 {
		return nil, fmt.Errorf("googlejobs: expected 1–20 job rows; empty or capped output needs inspection")
	}
	jobs := make([]Job, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		links := []string{}
		for _, l := range r.Links {
			if link := apifyApplicationURL(l.Link); link != "" {
				links = append(links, link)
			}
		}
		// The actor publishes no native Google id. A deterministic application URL
		// is the identity; a search-page URL or an invented id must never substitute.
		sort.Strings(links)
		body := apifyJobBody("", r.Description)
		if len(links) == 0 || strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company) == "" || strings.TrimSpace(r.Location) == "" || body == "" {
			return nil, fmt.Errorf("googlejobs: incomplete job or missing application URL")
		}
		link := links[0]
		if seen[link] {
			continue
		}
		seen[link] = true
		jobs = append(jobs, Job{ExternalID: link, URL: link, Title: r.Title, Company: r.Company, Location: r.Location, Description: body})
	}
	return jobs, nil
}

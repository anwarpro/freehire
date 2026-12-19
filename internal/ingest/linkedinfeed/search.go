package linkedinfeed

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

const SearchChargeUSD = 0.10
const searchActor = "bebity~linkedin-jobs-scraper"

// Bangladesh is searched daily. Secondary Asian and international markets
// rotate within the same paid batch, keeping discovery and spending bounded.
var asianMarkets = []string{"India", "Singapore", "Malaysia", "Indonesia", "Vietnam", "Thailand", "Philippines", "Pakistan", "Sri Lanka", "Nepal", "Japan", "South Korea", "Taiwan", "United Arab Emirates", "Saudi Arabia"}

var internationalMarkets = []string{"United Kingdom", "United States", "Canada", "Australia", "Germany", "Netherlands", "Ireland", "New Zealand"}

func SearchLocations(now time.Time) []string {
	day := int(now.UTC().Unix() / 86400)
	return []string{"Bangladesh", asianMarkets[day%len(asianMarkets)], internationalMarkets[day%len(internationalMarkets)]}
}

type searchRow struct {
	ID          string `json:"id"`
	URL         string `json:"jobUrl"`
	Title       string `json:"title"`
	Company     string `json:"companyName"`
	Location    string `json:"location"`
	Description string `json:"description"`
	Published   string `json:"publishedAt"`
	State       string `json:"jobState"`
}

// SearchJobs returns the same canonical LinkedIn job identities as the native
// adapter. Company enrichment and hiring-contact add-ons are explicitly off.
func (a *Apify) SearchJobs(ctx context.Context, now time.Time) ([]sources.Job, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	locations := SearchLocations(now)
	input := map[string]any{
		"titles":    []string{`"software engineer" OR "software developer" OR "frontend developer" OR "backend developer" OR "QA engineer" OR "data analyst"`},
		"locations": locations, "rows": 20, "publishedAt": "r604800",
		"companyProfile": false, "enrichCompany": false,
	}
	run, err := a.run(ctx, searchActor, input, SearchChargeUSD, 180, 2048, 60)
	if err != nil {
		return nil, err
	}
	var rows []searchRow
	if err = a.request(ctx, http.MethodGet, "/datasets/"+run.Dataset+"/items?format=json&limit=61", nil, &rows); err != nil {
		return nil, err
	}
	return parseSearchRows(rows)
}

func parseSearchRows(rows []searchRow) ([]sources.Job, error) {
	if len(rows) > 60 {
		return nil, fmt.Errorf("Apify search exceeded the 60-job limit")
	}
	jobs := make([]sources.Job, 0, len(rows))
	seen := map[string]bool{}
	readable, unreadable := 0, 0
	for _, row := range rows {
		id := sources.LinkedInJobID(row.URL)
		if id == "" || row.ID != id {
			return nil, fmt.Errorf("Apify search returned an invalid LinkedIn identity")
		}
		if row.State == "CLOSED" || seen[id] {
			continue
		}
		seen[id] = true
		if strings.TrimSpace(row.Title) == "" || strings.TrimSpace(row.Company) == "" || strings.TrimSpace(row.Location) == "" || strings.TrimSpace(row.Description) == "" {
			// Keep incomplete identities visible to listing-quality checks, but never
			// write a job with a fabricated employer or an empty body.
			jobs = append(jobs, sources.Job{ExternalID: id, URL: "https://www.linkedin.com/jobs/view/" + id + "/", Unreadable: true})
			unreadable++
			continue
		}
		readable++
		job := sources.Job{ExternalID: id, URL: "https://www.linkedin.com/jobs/view/" + id + "/", Title: row.Title, Company: row.Company, Location: row.Location, Description: "<p>" + strings.ReplaceAll(html.EscapeString(row.Description), "\n", "<br>") + "</p>"}
		job.PostedAt = sources.ParseRFC3339(row.Published)
		if job.PostedAt == nil {
			job.PostedAt = sources.ParseDate(row.Published)
		}
		jobs = append(jobs, job)
	}
	if readable == 0 && unreadable > 0 {
		return nil, fmt.Errorf("Apify search returned no readable LinkedIn jobs")
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		return locationPriority(jobs[i].Location) < locationPriority(jobs[j].Location)
	})
	return jobs, nil
}

// Prioritize student markets without rejecting valid international postings.
func locationPriority(location string) int {
	location = strings.ToLower(strings.TrimSpace(location))
	matches := func(country string) bool {
		return location == strings.ToLower(country) || strings.HasSuffix(location, ", "+strings.ToLower(country))
	}
	if matches("Bangladesh") {
		return 0
	}
	for _, country := range asianMarkets {
		if matches(country) {
			return 1
		}
	}
	return 2
}

// MonthlyUsage includes the entire account, including other actors and storage.
// A failed read prevents paid collection rather than guessing remaining credit.
func (a *Apify) MonthlyUsage(ctx context.Context) (used, limit float64, err error) {
	var response struct {
		Data struct {
			Current struct {
				Used float64 `json:"monthlyUsageUsd"`
			} `json:"current"`
			Limits struct {
				Limit float64 `json:"maxMonthlyUsageUsd"`
			} `json:"limits"`
		} `json:"data"`
	}
	if err = a.request(ctx, http.MethodGet, "/users/me/limits", nil, &response); err != nil {
		return 0, 0, err
	}
	return response.Data.Current.Used, response.Data.Limits.Limit, nil
}

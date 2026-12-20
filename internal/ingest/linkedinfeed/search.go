package linkedinfeed

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

// SearchChargeUSD reserves the entire paid run against the shared daily/monthly ledger.
// At the current highest base rate, 120 jobs cost $0.18 before actor-start overhead.
const SearchChargeUSD = 0.20
const SearchMaxJobs = 120
const searchRowsPerURL = 10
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

// SearchURLs partitions discovery so Bangladesh and early-career roles cannot be
// crowded out by the first keyword/foreign market. Every family has an independent
// recent/newest slice and an all-age/relevance slice for older still-listed jobs.
func SearchURLs(now time.Time) []string {
	families := []string{
		`"full stack" OR "full-stack" OR fullstack OR "MERN developer" OR "MEAN developer"`,
		`frontend OR "front-end" OR "front end" OR "React developer" OR "UI engineer"`,
		`backend OR "back-end" OR "back end" OR "Node.js developer" OR "Laravel developer" OR "Django developer"`,
		`(junior OR "entry level" OR fresher OR graduate) AND (developer OR "software engineer" OR "web engineer")`,
		`(intern OR internship OR trainee) AND (developer OR "software engineer" OR "web engineer")`,
	}
	searches := make([]string, 0, 12)
	for _, keywords := range families {
		for _, recent := range []bool{true, false} {
			searches = append(searches, linkedInSearchURL(keywords, "Bangladesh", recent))
		}
	}
	locations := SearchLocations(now)
	regional := `"software engineer" OR "software developer" OR fullstack OR frontend OR backend OR "QA engineer" OR "data analyst"`
	for _, location := range locations[1:] {
		searches = append(searches, linkedInSearchURL(regional, location, false))
	}
	return searches
}

func linkedInSearchURL(keywords, location string, recent bool) string {
	params := url.Values{"keywords": {keywords}, "location": {location}, "sortBy": {"R"}}
	if recent {
		params.Set("f_TPR", "r604800")
		params.Set("sortBy", "DD")
	}
	return "https://www.linkedin.com/jobs/search/?" + params.Encode()
}

// SearchJobs returns canonical LinkedIn identities, full bodies and source dates.
// Listing presence admits old postings; age alone never closes or excludes a job.
// Company enrichment and hiring-contact add-ons remain explicitly off.
func (a *Apify) SearchJobs(ctx context.Context, now time.Time) ([]sources.Job, error) {
	return a.searchJobs(ctx, SearchURLs(now))
}

func (a *Apify) searchJobs(ctx context.Context, urls []string) ([]sources.Job, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	type startURL struct {
		URL string `json:"url"`
	}
	entries := make([]startURL, 0, len(urls))
	for _, raw := range urls {
		entries = append(entries, startURL{URL: raw})
	}
	input := map[string]any{"startUrls": entries, "maxRowsPerUrl": searchRowsPerURL, "companyProfile": false, "enrichCompany": false}
	run, err := a.run(ctx, searchActor, input, SearchChargeUSD, 180, 2048, SearchMaxJobs)
	if err != nil {
		return nil, err
	}
	var rows []searchRow
	if err = a.request(ctx, http.MethodGet, fmt.Sprintf("/datasets/%s/items?format=json&limit=%d", run.Dataset, SearchMaxJobs+1), nil, &rows); err != nil {
		return nil, err
	}
	return parseSearchRows(rows)
}

func parseSearchRows(rows []searchRow) ([]sources.Job, error) {
	if len(rows) > SearchMaxJobs {
		return nil, fmt.Errorf("Apify search exceeded the %d-job limit", SearchMaxJobs)
	}
	jobs := make([]sources.Job, 0, len(rows))
	seen := map[string]int{}
	readable, unreadable := 0, 0
	for _, row := range rows {
		id := sources.LinkedInJobID(row.URL)
		if id == "" || row.ID != id {
			return nil, fmt.Errorf("Apify search returned an invalid LinkedIn identity")
		}
		if strings.EqualFold(strings.TrimSpace(row.State), "CLOSED") {
			continue
		}
		index, duplicate := seen[id]
		if duplicate && !jobs[index].Unreadable {
			continue
		}
		incomplete := strings.TrimSpace(row.Title) == "" || strings.TrimSpace(row.Company) == "" || strings.TrimSpace(row.Location) == "" || strings.TrimSpace(row.Description) == ""
		if incomplete {
			if duplicate {
				continue
			}
			// An incomplete copy must not hide a complete copy from another search slice.
			seen[id] = len(jobs)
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
		if duplicate {
			jobs[index] = job
			unreadable--
		} else {
			seen[id] = len(jobs)
			jobs = append(jobs, job)
		}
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

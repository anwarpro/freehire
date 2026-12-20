package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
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
	reviews, err := glassdoorReviews(os.Getenv("GLASSDOOR_POSTING_OVERRIDES"))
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
	return parseGlassdoorRowsReviewed(rows, reviews)
}
func parseGlassdoorRows(rows []glassdoorRow) ([]Job, error) {
	return parseGlassdoorRowsReviewed(rows, nil)
}

func parseGlassdoorRowsReviewed(rows []glassdoorRow, reviews map[string]glassdoorReview) ([]Job, error) {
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
		company := r.Company.Name
		if review, ok := reviews[r.ID]; ok && review.Provider == company {
			company = review.Display
			sum := sha256.Sum256([]byte(body))
			if review.ExpectedDescriptionSHA256 != "" && hex.EncodeToString(sum[:]) == review.ExpectedDescriptionSHA256 {
				body = apifyJobBody(review.Description, "")
			}
		}
		// The source's partner URL carries this native id with tracking parameters.
		// Its stable form remains a Glassdoor job link, not a fabricated employer URL.
		jobs = append(jobs, Job{ExternalID: r.ID, URL: "https://www.glassdoor.com/partner/jobListing.htm?jobListingId=" + r.ID, Title: r.Title, Company: company, Location: r.Location, Description: body})
	}
	if readable == 0 && unreadable > 0 {
		return nil, fmt.Errorf("glassdoor: no complete jobs in the returned dataset")
	}
	return jobs, nil
}

// Reviewed source corrections are native-ID specific. A body correction applies
// only to the exact provider snapshot reviewed against the live posting.
type glassdoorReview struct {
	Provider                  string `json:"provider"`
	Display                   string `json:"display"`
	ExpectedDescriptionSHA256 string `json:"expected_description_sha256,omitempty"`
	Description               string `json:"description,omitempty"`
}

func glassdoorReviews(raw string) (map[string]glassdoorReview, error) {
	if len(raw) > 65536 {
		return nil, fmt.Errorf("GLASSDOOR_POSTING_OVERRIDES exceeds 64 KiB")
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var reviews map[string]glassdoorReview
	if err := json.Unmarshal([]byte(raw), &reviews); err != nil || len(reviews) > 20 {
		return nil, fmt.Errorf("invalid reviewed Glassdoor corrections; maximum 20")
	}
	for id, r := range reviews {
		if !glassdoorID.MatchString(id) {
			return nil, fmt.Errorf("invalid reviewed Glassdoor identity")
		}
		for _, name := range []string{r.Provider, r.Display} {
			if strings.TrimSpace(name) == "" || len(name) > 200 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				return nil, fmt.Errorf("invalid reviewed Glassdoor employer label")
			}
		}
		if r.Description != "" || r.ExpectedDescriptionSHA256 != "" {
			digest, err := hex.DecodeString(r.ExpectedDescriptionSHA256)
			if err != nil || len(digest) != sha256.Size || r.ExpectedDescriptionSHA256 != strings.ToLower(r.ExpectedDescriptionSHA256) || len(r.Description) > 32768 || apifyJobBody(r.Description, "") == "" {
				return nil, fmt.Errorf("reviewed Glassdoor body requires an exact snapshot digest and a complete sanitized body")
			}
		}
	}
	return reviews, nil
}

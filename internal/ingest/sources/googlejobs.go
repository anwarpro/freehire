package sources

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Google Jobs uses a source-owned native id and the exact Google job share link.
type googlejobs struct{ api *ApifyTransport }

func NewGoogleJobs() Source              { return googlejobs{api: newJobApifyTransport()} }
func (googlejobs) Provider() string      { return "googlejobs" }
func (googlejobs) boardless()            {}
func (googlejobs) aggregator()           {}
func (googlejobs) selfClosing()          {}
func (googlejobs) RunChargeUSD() float64 { return 0.10 }

type googleJobsRow struct {
	ID          string `json:"job_id"`
	Title       string `json:"title"`
	Company     string `json:"company_name"`
	Location    string `json:"location"`
	Description string `json:"description"`
	ShareLink   string `json:"share_link"`
	Detected    struct {
		Schedule string `json:"schedule_type"`
		Remote   *bool  `json:"work_from_home"`
	} `json:"detected_extensions"`
}

var googleJobsNativeID = regexp.MustCompile(`^[A-Za-z0-9_+/=-]+$`)

func (s googlejobs) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	query, err := jobSearchSetting("GOOGLE_JOBS_QUERY", "software engineer jobs")
	if err != nil {
		return nil, err
	}
	location, err := jobSearchSetting("GOOGLE_JOBS_LOCATION", "Dhaka, Bangladesh")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []googleJobsRow
	input := map[string]any{"query": query, "location": location, "country": "None", "language": "en", "num_results": 20, "max_pagination": 1, "max_delay": 1}
	if err := s.api.jobRows(ctx, "johnvc~google-jobs-scraper", input, &rows); err != nil {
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
		link := apifyApplicationURL(r.ShareLink)
		u, err := url.Parse(link)
		body := apifyJobBody("", r.Description)
		if len(r.ID) > 2048 || !googleJobsNativeID.MatchString(r.ID) || !apifyJobHost(link, "google.com") || err != nil || u.Path != "/search" || u.Query().Get("htidocid") == "" || strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company) == "" || strings.TrimSpace(r.Location) == "" || body == "" {
			return nil, fmt.Errorf("googlejobs: incomplete job or invalid native identity/share link")
		}
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		job := Job{ExternalID: r.ID, URL: link, Title: r.Title, Company: r.Company, Location: r.Location, Description: body}
		switch strings.ToLower(r.Detected.Schedule) {
		case "full-time":
			job.EmploymentType = "full_time"
		case "part-time":
			job.EmploymentType = "part_time"
		case "contractor", "contract":
			job.EmploymentType = "contract"
		case "internship":
			job.EmploymentType = "internship"
		}
		if r.Detected.Remote != nil && *r.Detected.Remote {
			job.Remote = true
			job.WorkMode = "remote"
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Indeed is bounded discovery plus explicit status checks for tracked native jobs.
// Missing a search result never means the posting has closed.
const IndeedRevalidationLimit = 20
const indeedMaxRows = 40

type indeed struct {
	api     *ApifyTransport
	tracked []string
}

func NewIndeed() Source { return NewIndeedWithRevalidation(nil) }
func NewIndeedWithRevalidation(ids []string) Source {
	return indeed{api: newJobApifyTransport(), tracked: append([]string(nil), ids...)}
}
func (indeed) Provider() string      { return "indeed" }
func (indeed) boardless()            {}
func (indeed) aggregator()           {}
func (indeed) selfClosing()          {}
func (indeed) RunChargeUSD() float64 { return 0.10 }

type indeedRow struct {
	ID        string `json:"id"`
	Title     string `json:"positionName"`
	Company   string `json:"company"`
	Location  string `json:"location"`
	URL       string `json:"url"`
	HTML      string `json:"descriptionHTML"`
	Text      string `json:"description"`
	Published string `json:"datePublished"`
	Expired   bool   `json:"isExpired"`
}

func (s indeed) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	query, err := jobSearchSetting("INDEED_QUERY", "software engineer")
	if err != nil {
		return nil, err
	}
	location, err := jobSearchSetting("INDEED_LOCATION", "Remote")
	if err != nil {
		return nil, err
	}
	country, err := jobSearchSetting("INDEED_COUNTRY", "IN")
	if err != nil {
		return nil, err
	}
	if !strings.Contains("|AQ|AR|AU|AT|BH|BE|BR|CA|CL|CN|CO|CR|CZ|DK|EC|EG|FI|FR|DE|GR|HK|HU|IN|ID|IE|IL|IT|JP|KW|LU|MX|MA|NL|NZ|NG|NO|OM|PK|PA|PE|PH|PL|PT|QA|RO|SA|SG|ZA|KR|ES|SE|CH|TW|TH|TR|UA|AE|GB|US|UY|VE|VN|", "|"+country+"|") {
		return nil, fmt.Errorf("INDEED_COUNTRY must be a supported Indeed country code; Bangladesh is not a supported country site")
	}
	labels, err := indeedCompanyLabels(os.Getenv("INDEED_COMPANY_DISPLAY_OVERRIDES"))
	if err != nil {
		return nil, err
	}
	if len(s.tracked) > IndeedRevalidationLimit {
		return nil, fmt.Errorf("indeed: tracked-job budget exceeded")
	}
	urls := make([]map[string]string, 0, len(s.tracked))
	seen := map[string]bool{}
	for _, id := range s.tracked {
		if !indeedID.MatchString(id) {
			return nil, fmt.Errorf("indeed: invalid tracked native identity")
		}
		if !seen[id] {
			urls = append(urls, map[string]string{"url": "https://www.indeed.com/viewjob?jk=" + id})
			seen[id] = true
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []indeedRow
	input := map[string]any{"position": query, "location": location, "country": country, "maxItemsPerSearch": 20, "parseCompanyDetails": false, "followApplyRedirects": false, "saveOnlyUniqueItems": true}
	if len(urls) > 0 {
		input["startUrls"] = urls
	}
	if err := s.api.jobRowsLimited(ctx, "misceres~indeed-scraper", input, &rows, indeedMaxRows); err != nil {
		return nil, fmt.Errorf("indeed: %w", err)
	}
	return parseIndeedRowsWithLabels(rows, labels)
}
func parseIndeedRows(rows []indeedRow) ([]Job, error) { return parseIndeedRowsWithLabels(rows, nil) }

func parseIndeedRowsWithLabels(rows []indeedRow, labels map[string]indeedCompanyLabel) ([]Job, error) {
	if len(rows) == 0 || len(rows) > indeedMaxRows {
		return nil, fmt.Errorf("indeed: expected 1–40 job rows; empty or capped output needs inspection")
	}
	jobs := make([]Job, 0, len(rows))
	seen := map[string]int{}
	for _, r := range rows {
		if !indeedID.MatchString(r.ID) || IndeedJobID(r.URL) != r.ID {
			return nil, fmt.Errorf("indeed: invalid or mismatched source identity")
		}
		index, duplicate := seen[r.ID]
		if duplicate && (jobs[index].Removed || !r.Expired) {
			continue
		}
		if r.Expired {
			j := Job{ExternalID: r.ID, URL: "https://www.indeed.com/viewjob?jk=" + r.ID, Removed: true}
			if duplicate {
				jobs[index] = j
			} else {
				seen[r.ID] = len(jobs)
				jobs = append(jobs, j)
			}
			continue
		}
		if strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company) == "" || strings.TrimSpace(r.Location) == "" {
			return nil, fmt.Errorf("indeed: incomplete job metadata")
		}
		body := apifyJobBody(r.HTML, r.Text)
		if body == "" {
			return nil, fmt.Errorf("indeed: job description missing")
		}
		company := r.Company
		if label, ok := labels[r.ID]; ok && label.Provider == company {
			company = label.Display
		}
		seen[r.ID] = len(jobs)
		jobs = append(jobs, Job{ExternalID: r.ID, URL: "https://www.indeed.com/viewjob?jk=" + r.ID, Title: r.Title, Company: company, Location: r.Location, Description: body, PostedAt: ParseDate(r.Published)})
	}
	return jobs, nil
}

var indeedID = regexp.MustCompile(`^[a-f0-9]{16}$`)

// IndeedJobID binds every refresh/expiry verdict to the actual source-owned URL.
func IndeedJobID(raw string) string {
	if !apifyJobHost(raw, "indeed.com") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	id := u.Query().Get("jk")
	if !indeedID.MatchString(id) {
		return ""
	}
	return id
}

// Reviewed, job-specific labels reconcile Indeed's API account name with its
// visible posting label. An expected-provider guard prevents a correction from
// following an unrelated future employer edit. Nothing is guessed or hardcoded.
type indeedCompanyLabel struct {
	Provider string `json:"provider"`
	Display  string `json:"display"`
}

func indeedCompanyLabels(raw string) (map[string]indeedCompanyLabel, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	if len(raw) > 8192 {
		return nil, fmt.Errorf("INDEED_COMPANY_DISPLAY_OVERRIDES exceeds 8 KiB")
	}
	var labels map[string]indeedCompanyLabel
	if err := json.Unmarshal([]byte(raw), &labels); err != nil || len(labels) > 20 {
		return nil, fmt.Errorf("INDEED_COMPANY_DISPLAY_OVERRIDES must be at most 20 reviewed native-ID label pairs")
	}
	for id, label := range labels {
		if !indeedID.MatchString(id) {
			return nil, fmt.Errorf("invalid reviewed Indeed identity")
		}
		for _, name := range []string{label.Provider, label.Display} {
			if strings.TrimSpace(name) == "" || len(name) > 200 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				return nil, fmt.Errorf("reviewed Indeed names must be non-empty, at most 200 bytes and contain no controls")
			}
		}
	}
	return labels, nil
}

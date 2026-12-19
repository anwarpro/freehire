package sources

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Indeed is a recent search slice, never a complete catalogue or closure signal.
type indeed struct{ api *ApifyTransport }

func NewIndeed() Source              { return indeed{api: newJobApifyTransport()} }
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
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var rows []indeedRow
	input := map[string]any{"position": query, "location": location, "country": country, "maxItemsPerSearch": 20, "parseCompanyDetails": false, "followApplyRedirects": false, "saveOnlyUniqueItems": true}
	if err := s.api.jobRows(ctx, "misceres~indeed-scraper", input, &rows); err != nil {
		return nil, fmt.Errorf("indeed: %w", err)
	}
	return parseIndeedRows(rows)
}
func parseIndeedRows(rows []indeedRow) ([]Job, error) {
	if len(rows) == 0 || len(rows) > 20 {
		return nil, fmt.Errorf("indeed: expected 1–20 job rows; empty or capped output needs inspection")
	}
	jobs := make([]Job, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		if !indeedID.MatchString(r.ID) || !apifyJobHost(r.URL, "indeed.com") || strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Company) == "" || strings.TrimSpace(r.Location) == "" {
			return nil, fmt.Errorf("indeed: incomplete job or invalid source identity")
		}
		body := apifyJobBody(r.HTML, r.Text)
		if body == "" {
			return nil, fmt.Errorf("indeed: job description missing")
		}
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		jobs = append(jobs, Job{ExternalID: r.ID, URL: "https://www.indeed.com/viewjob?jk=" + r.ID, Title: r.Title, Company: r.Company, Location: r.Location, Description: body, PostedAt: ParseDate(r.Published)})
	}
	return jobs, nil
}

var indeedID = regexp.MustCompile(`^[a-f0-9]{16}$`)

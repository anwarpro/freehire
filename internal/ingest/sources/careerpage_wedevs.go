package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/location"
)

const weDevsCareerURL = "https://wedevs.com/career/"
const weDevsRecruitmentURL = "https://lounge.wedevs.com/wp-json/erp/v1/hrm/recruitment/jobs?status=publish&per_page=100"

var weDevsTestTitle = regexp.MustCompile(`(?i)^(?:test|testing|dummy|sample|demo)(?:\s+(?:job|post|posting|position|role))?(?:\s*\d+)?$`)

type weDevsOpening struct {
	ID              json.Number `json:"id"`
	Title           string      `json:"title"`
	Status          string      `json:"status"`
	URL             string      `json:"guid"`
	Published       string      `json:"publish_date"`
	Expires         string      `json:"expire_date"`
	Location        string      `json:"location"`
	Employment      string      `json:"employment_type"`
	Remote          bool        `json:"remote_job"`
	AddressLocality string      `json:"address_locality"`
	AddressCountry  string      `json:"address_country"`
}

// The public career page moved its opening list to this WP ERP endpoint. Keep the
// existing careerpage board and URL-derived job identities, including stored profiles.
func (s careerPage) fetchWeDevs(ctx context.Context, e CompanyEntry, cfg CareerPageConfig) ([]Job, error) {
	getter, ok := s.http.(JSONGetter)
	if !ok {
		return nil, fmt.Errorf("careerpage: weDevs recruitment transport unavailable")
	}
	root, err := s.http.GetHTML(ctx, e.Board)
	if err != nil {
		return nil, err
	}
	contract := innerHTML(root)
	if len(careerNodes(root, "[data-openings]")) != 1 || !strings.Contains(contract, weDevsRecruitmentURL) || !strings.Contains(contract, "90*") || !strings.Contains(contract, "864e5") || !strings.Contains(contract, "test|testing|dummy|sample|demo") {
		return nil, fmt.Errorf("careerpage: weDevs public recruitment contract changed")
	}
	var response struct {
		Jobs *[]weDevsOpening `json:"jobs"`
	}
	if err := getter.GetJSON(ctx, weDevsRecruitmentURL, &response); err != nil {
		return nil, fmt.Errorf("careerpage: weDevs recruitment: %w", err)
	}
	// The page itself requests 100. A saturated response cannot prove a whole list;
	// never authorize closure from a possibly truncated first page.
	if response.Jobs == nil || len(*response.Jobs) >= 100 {
		return nil, fmt.Errorf("careerpage: incomplete weDevs recruitment inventory")
	}
	base, _ := url.Parse(e.Board)
	ids, urls := map[string]bool{}, map[string]bool{}
	jobs := []Job{}
	now := time.Now()
	for _, row := range *response.Jobs {
		id, idErr := row.ID.Int64()
		if idErr != nil || id <= 0 || row.Title == "" || row.Status != "publish" || ids[row.ID.String()] {
			return nil, fmt.Errorf("careerpage: invalid or duplicate weDevs opening")
		}
		ids[row.ID.String()] = true
		loc, err := careerLink(base, row.URL, cfg.DetailHosts)
		if err != nil {
			return nil, err
		}
		u, _ := url.Parse(loc)
		if u.Hostname() != "lounge.wedevs.com" || !strings.HasPrefix(u.Path, "/job/") || urls[loc] {
			return nil, fmt.Errorf("careerpage: invalid weDevs posting identity")
		}
		urls[loc] = true
		visible, deadline, err := weDevsVisible(row, now)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}
		detail, err := s.http.GetHTML(ctx, loc)
		if err != nil {
			return nil, fmt.Errorf("careerpage: weDevs detail: %w", err)
		}
		title := careerText(detail, cfg.Title)
		body := careerBody(detail, cfg.Body)
		if !strings.EqualFold(strings.Join(strings.Fields(title), " "), strings.Join(strings.Fields(row.Title), " ")) || body == "" || careerText(detail, cfg.Body) == "" {
			return nil, fmt.Errorf("careerpage: incomplete or mismatched weDevs detail")
		}
		countries := []string(nil)
		if country := location.NormalizeCountry(row.AddressCountry); country != "" {
			countries = []string{country}
		}
		jobs = append(jobs, Job{Countries: countries, ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Title: title, Description: body, Location: firstNonEmpty(row.Location, strings.Trim(strings.Join([]string{row.AddressLocality, row.AddressCountry}, ", "), ", ")), Remote: row.Remote, EmploymentType: weDevsEmployment(row.Employment), PostedAt: parseRFC3339OrDate(row.Published), ApplicationDeadline: deadline})
	}
	return jobs, nil
}

// These are the employer's published frontend rules, not catalogue-invented
// expiry: omit test titles, expired date-only postings, and undated jobs older
// than 90 days. The page evaluates calendar dates in UTC and includes expiry day.
func weDevsVisible(row weDevsOpening, now time.Time) (bool, *time.Time, error) {
	if weDevsTestTitle.MatchString(strings.TrimSpace(row.Title)) {
		return false, nil, nil
	}
	date := func(raw string) (*time.Time, error) {
		if raw == "" {
			return nil, nil
		}
		if len(raw) < 10 {
			return nil, fmt.Errorf("careerpage: unreadable weDevs date")
		}
		t, err := time.Parse("2006-01-02", raw[:10])
		if err != nil {
			return nil, fmt.Errorf("careerpage: unreadable weDevs date")
		}
		return &t, nil
	}
	expires, err := date(row.Expires)
	if err != nil {
		return false, nil, err
	}
	if expires != nil {
		until := expires.AddDate(0, 0, 1)
		return now.Before(until), &until, nil
	}
	published, err := date(row.Published)
	if err != nil {
		return false, nil, err
	}
	if published != nil && !now.Before(published.AddDate(0, 0, 90)) {
		return false, nil, nil
	}
	return true, nil, nil
}
func weDevsEmployment(raw string) string {
	switch strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(raw, "-", ""), "_", "")) {
	case "permanent", "fulltime":
		return "full_time"
	case "parttime":
		return "part_time"
	case "contract":
		return "contract"
	case "temporary":
		return "temporary"
	case "intern", "internship":
		return "internship"
	default:
		return ""
	}
}

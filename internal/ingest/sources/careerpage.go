package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/vocab"

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

// CareerPageConfig describes a server-rendered career listing. Empty selectors use
// schema.org JobPosting. Selectors are curator configuration, never executable code.
type CareerPageConfig struct {
	ReviewedCompany    bool              `json:"reviewed_company,omitempty"`
	StructuredMetadata bool              `json:"structured_metadata,omitempty"`
	Status             string            `json:"status,omitempty"`
	StatusMap          map[string]string `json:"status_map,omitempty"`
	Category           string            `json:"category,omitempty"`
	CategoryMap        map[string]string `json:"category_map,omitempty"`
	Links              string            `json:"links,omitempty"`
	Title              string            `json:"title,omitempty"`
	Body               string            `json:"body,omitempty"`
	Location           string            `json:"location,omitempty"`
	Posted             string            `json:"posted,omitempty"`
	Deadline           string            `json:"deadline,omitempty"`
	DeadlineFormat     string            `json:"deadline_format,omitempty"`
	DeadlineTimezone   string            `json:"deadline_timezone,omitempty"`
	DeadlineOptional   bool              `json:"deadline_optional,omitempty"`
	Next               string            `json:"next,omitempty"`
	EmptyText          string            `json:"empty_text,omitempty"`
	DetailHosts        []string          `json:"detail_hosts,omitempty"`
	DefaultLocation    string            `json:"default_location,omitempty"`
}

// CareerPageURL canonicalizes a crawl identity without discarding meaningful query parameters.
func CareerPageURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") || len(raw) > 2048 || strings.ContainsAny(raw, "\x00\r\n\t") {
		return "", fmt.Errorf("career page must be an absolute HTTPS URL without credentials")
	}
	u.Host = strings.ToLower(u.Hostname())
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(k, "utm_") {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (c CareerPageConfig) Validate() error {
	if c.StructuredMetadata && (c.Links == "" || c.Body == "" || c.Posted != "") {
		return fmt.Errorf("structured metadata requires custom links/body and no posted selector")
	}
	for _, s := range []string{c.Links, c.Title, c.Body, c.Location, c.Posted, c.Deadline, c.Category, c.Status, c.Next} {
		if len(s) > 512 {
			return fmt.Errorf("selector exceeds 512 characters")
		}
		if s != "" {
			if _, err := cascadia.ParseGroup(s); err != nil {
				return fmt.Errorf("invalid CSS selector: %w", err)
			}
		}
	}
	if len(c.EmptyText) > 200 || len(c.DefaultLocation) > 200 || len(c.DetailHosts) > 5 {
		return fmt.Errorf("career configuration exceeds limits")
	}
	if c.EmptyText != "" && len(strings.TrimSpace(c.EmptyText)) < 8 {
		return fmt.Errorf("empty-list notice must have at least eight characters")
	}
	if c.Status != "" && (c.Links == "" || c.Body == "") {
		return fmt.Errorf("status selectors require custom job-link and description selectors")
	}
	if (c.Status != "" && len(c.StatusMap) == 0) || (len(c.StatusMap) > 0 && c.Status == "") || len(c.StatusMap) > 10 {
		return fmt.Errorf("status mappings require a selector and one to ten labels")
	}
	statusLabels := make(map[string]bool)
	for label, state := range c.StatusMap {
		normalized := strings.ToLower(strings.Join(strings.Fields(label), " "))
		if len(normalized) < 8 || len(label) > 200 || statusLabels[normalized] || (state != "open" && state != "closed") {
			return fmt.Errorf("status mappings require unique explicit notices and open/closed values")
		}
		statusLabels[normalized] = true
	}
	if c.Category != "" && (c.Body == "" || c.Links == "") {
		return fmt.Errorf("category selectors require custom job-link and description selectors")
	}
	if len(c.CategoryMap) > 30 || (len(c.CategoryMap) > 0 && c.Category == "") {
		return fmt.Errorf("category mappings require a category selector and at most 30 labels")
	}
	seenLabels := make(map[string]bool)
	for label, category := range c.CategoryMap {
		normalized := strings.ToLower(strings.Join(strings.Fields(label), " "))
		if normalized == "" || len(label) > 200 || seenLabels[normalized] || !slices.Contains(vocab.CategoryValues, category) {
			return fmt.Errorf("category mappings require unique nonempty labels and canonical category values")
		}
		seenLabels[normalized] = true
	}
	if c.Deadline != "" && (c.Body == "" || c.Links == "") {
		return fmt.Errorf("deadline selectors require custom job-link and description selectors")
	}
	if c.Deadline == "" && (c.DeadlineFormat != "" || c.DeadlineTimezone != "" || c.DeadlineOptional) {
		return fmt.Errorf("deadline options require a deadline selector")
	}
	switch c.DeadlineFormat {
	case "", "iso", "day_month_year", "day_month_name_year", "english_date":
	default:
		return fmt.Errorf("unsupported deadline format")
	}
	if len(c.DeadlineTimezone) > 100 {
		return fmt.Errorf("deadline timezone exceeds limit")
	}
	if c.DeadlineTimezone != "" {
		if _, err := time.LoadLocation(c.DeadlineTimezone); err != nil {
			return fmt.Errorf("invalid deadline timezone")
		}
	}
	for _, host := range c.DetailHosts {
		if host == "" || strings.ContainsAny(host, "/:?#@ \t\n") {
			return fmt.Errorf("detail hosts must be hostnames")
		}
	}
	return nil
}

type careerPage struct{ http HTMLGetter }

func NewCompanyCareerPage(c HTMLGetter) Source { return careerPage{http: c} }
func (careerPage) Provider() string            { return "careerpage" }

// Every configured page must terminate its pagination; an error, loop, cap or
// unreadable detail fails the board, so a failed crawl cannot authorize closure.
func (careerPage) fullBoardListing() {}

func careerNodes(root *html.Node, selector string) []*html.Node {
	if selector == "" {
		return nil
	}
	sel, err := cascadia.ParseGroup(selector)
	if err != nil {
		return nil
	}
	return cascadia.QueryAll(root, sel)
}
func careerText(root *html.Node, selector string) string {
	nodes := careerNodes(root, selector)
	if len(nodes) == 0 {
		return ""
	}
	return strings.Join(strings.Fields(textContent(nodes[0])), " ")
}
func careerBody(root *html.Node, selector string) string {
	var b strings.Builder
	for _, n := range careerNodes(root, selector) {
		b.WriteString(innerHTML(n))
		b.WriteString("\n")
	}
	return sanitizeHTML(b.String())
}
func careerVisibleText(root *html.Node) string {
	var b strings.Builder
	walk(root, func(n *html.Node) bool {
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "head" || n.Data == "template") {
			return false
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		return true
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
func careerIdentity(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
func careerLink(base *url.URL, raw string, hosts []string) (string, error) {
	ref, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u := base.ResolveReference(ref)
	canonical, err := CareerPageURL(u.String())
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		allowed := false
		for _, host := range hosts {
			if strings.EqualFold(host, u.Hostname()) {
				allowed = true
			}
		}
		if !allowed {
			return "", fmt.Errorf("job link leaves configured host: %s", u.Hostname())
		}
	}
	return canonical, nil
}

func (s careerPage) Fetch(ctx context.Context, e CompanyEntry) ([]Job, error) {
	raw, err := CareerPageURL(e.Board)
	if err != nil {
		return nil, err
	}
	cfg := CareerPageConfig{}
	if e.CareerPage != nil {
		cfg = *e.CareerPage
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.ReviewedCompany && strings.TrimSpace(e.Company) == "" {
		return nil, fmt.Errorf("careerpage: reviewed company label is required")
	}
	if raw == weDevsCareerURL && cfg.Body == ".erp-recruitment-description" && strings.Contains(cfg.Links, "data-openings-list") {
		return s.fetchWeDevs(ctx, e, cfg)
	}
	base, _ := url.Parse(raw)
	next := raw
	visited := map[string]bool{}
	links := map[string]bool{}
	jobs := []Job{}
	for page := 0; next != ""; page++ {
		if page >= 20 || visited[next] {
			return nil, fmt.Errorf("careerpage: pagination cap or loop")
		}
		visited[next] = true
		root, err := s.http.GetHTML(ctx, next)
		if err != nil {
			return nil, fmt.Errorf("careerpage: listing: %w", err)
		}
		if cfg.Links == "" {
			for _, node := range LDJobPostings(root) {
				job, err := careerLD(node, e, next, cfg.DefaultLocation)
				if err != nil {
					return nil, err
				}
				if !links[job.URL] {
					links[job.URL] = true
					jobs = append(jobs, job)
				}
			}
		}
		selector := cfg.Links
		if selector == "" {
			selector, err = careerTemplateLinks(root)
			if err != nil {
				return nil, err
			}
		}
		count := len(careerNodes(root, selector))
		for _, n := range careerNodes(root, selector) {
			href := Attr(n, "href")
			if href == "" {
				return nil, fmt.Errorf("careerpage: job-link selector matched a node without href")
			}
			loc, err := careerLink(base, href, cfg.DetailHosts)
			if err != nil {
				return nil, err
			}
			if loc == raw || links[loc] {
				continue
			}
			links[loc] = true
			if len(links) > 200 {
				return nil, fmt.Errorf("careerpage: more than 200 jobs; configure a dedicated adapter")
			}
			if cfg.Links == "" {
				if title, closed := careerExpiredAWSMCard(n); closed {
					if title == "" {
						return nil, fmt.Errorf("careerpage: expired WordPress card lacks a title")
					}
					jobs = append(jobs, Job{ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Title: title, Removed: true})
					continue
				}
			}
			detail, err := s.http.GetHTML(ctx, loc)
			if err != nil {
				jobs = append(jobs, Job{ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Unreadable: true})
				continue
			}
			var job Job
			if cfg.Body == "" {
				nodes := LDJobPostings(detail)
				if len(nodes) != 1 {
					jobs = append(jobs, Job{ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Unreadable: true})
					continue
				}
				// Preserve structured facts; use the configured detail location only
				// when JobPosting omits a usable address.
				job, err = careerLD(nodes[0], e, loc, firstNonEmpty(careerText(detail, cfg.Location), cfg.DefaultLocation))
				if err != nil {
					jobs = append(jobs, Job{ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Unreadable: true})
					continue
				}
			} else {
				titleSelector := cfg.Title
				if titleSelector == "" {
					titleSelector = "h1"
				}
				job = Job{Title: careerText(detail, titleSelector), Description: careerBody(detail, cfg.Body), Company: e.Company, URL: loc, Location: firstNonEmpty(careerText(detail, cfg.Location), cfg.DefaultLocation)}
				if cfg.Posted != "" {
					nodes := careerNodes(detail, cfg.Posted)
					if len(nodes) > 0 {
						job.PostedAt = parseRFC3339OrDate(firstNonEmpty(Attr(nodes[0], "datetime"), textContent(nodes[0])))
					}
				}
				if job.Title == "" || job.Description == "" {
					jobs = append(jobs, Job{ExternalID: careerIdentity(loc), URL: loc, Company: e.Company, Unreadable: true})
					continue
				}
				if cfg.StructuredMetadata {
					nodes := LDJobPostings(detail)
					if len(nodes) != 1 {
						return nil, fmt.Errorf("careerpage: structured metadata requires exactly one JobPosting at %s", loc)
					}
					metadata, err := careerLD(nodes[0], e, loc, job.Location)
					if err != nil {
						return nil, fmt.Errorf("careerpage: structured metadata: %w", err)
					}
					normalize := func(s string) string {
						return strings.ToLower(strings.Join(strings.Fields(stdhtml.UnescapeString(s)), " "))
					}
					if normalize(metadata.Title) != normalize(job.Title) {
						return nil, fmt.Errorf("careerpage: structured metadata title does not match the selected role at %s", loc)
					}
					metadata.Title, metadata.Description = job.Title, job.Description
					job = metadata
				}
			}
			if cfg.Deadline != "" {
				deadline, err := careerHTMLDeadline(detail, cfg)
				if err != nil {
					return nil, fmt.Errorf("careerpage: detail deadline: %w", err)
				}
				if deadline != nil && (job.ApplicationDeadline == nil || deadline.Before(*job.ApplicationDeadline)) {
					job.ApplicationDeadline = deadline
				}
				job.Removed = job.Removed || (deadline != nil && !deadline.After(time.Now()))
			}
			if cfg.Status != "" {
				nodes := careerNodes(detail, cfg.Status)
				if len(nodes) != 1 {
					return nil, fmt.Errorf("careerpage: status selector must match exactly one region at %s", loc)
				}
				text := strings.ToLower(strings.Join(strings.Fields(careerVisibleText(nodes[0])), " "))
				state := ""
				for label, mapped := range cfg.StatusMap {
					if strings.Contains(text, strings.ToLower(strings.Join(strings.Fields(label), " "))) {
						if state != "" && state != mapped {
							return nil, fmt.Errorf("careerpage: conflicting application states at %s", loc)
						}
						state = mapped
					}
				}
				if state == "" {
					return nil, fmt.Errorf("careerpage: unrecognized application state at %s", loc)
				}
				job.Removed = job.Removed || state == "closed"
			}
			if cfg.Category != "" {
				nodes := careerNodes(detail, cfg.Category)
				if len(nodes) != 1 || strings.TrimSpace(textContent(nodes[0])) == "" {
					return nil, fmt.Errorf("careerpage: category selector must match one nonempty employer label at %s (matched %d)", loc, len(nodes))
				}
				label := strings.ToLower(strings.Join(strings.Fields(textContent(nodes[0])), " "))
				for raw, category := range cfg.CategoryMap {
					if strings.ToLower(strings.Join(strings.Fields(raw), " ")) == label {
						job.Category = category
						break
					}
				}
				// Unmapped employer labels retain the ordinary title-based classification.
			}
			job.URL = loc
			job.ExternalID = careerIdentity(loc)
			jobs = append(jobs, job)
		}
		if count == 0 && (len(LDJobPostings(root)) == 0 || cfg.Deadline != "" || cfg.Category != "" || cfg.Status != "") && (cfg.EmptyText == "" || !strings.Contains(strings.ToLower(careerVisibleText(root)), strings.ToLower(cfg.EmptyText))) {
			return nil, fmt.Errorf("careerpage: no verified jobs or configured empty-list notice; page may require JavaScript or changed markup")
		}
		next = ""
		nextSelector := cfg.Next
		if cfg.Links == "" && nextSelector == "" {
			nextSelector, err = careerTemplateNext(root)
			if err != nil {
				return nil, err
			}
		}
		if nextSelector != "" {
			nodes := careerNodes(root, nextSelector)
			if len(nodes) > 1 {
				return nil, fmt.Errorf("careerpage: pagination selector is ambiguous")
			}
			if len(nodes) == 1 {
				next, err = careerLink(base, Attr(nodes[0], "href"), nil)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	// A moderator can qualify a verified employer with its official domain when
	// another employer shares its brand. This never changes job geography or identity.
	if cfg.ReviewedCompany {
		for i := range jobs {
			jobs[i].Company = e.Company
		}
	}
	if len(jobs) > 200 {
		return nil, fmt.Errorf("careerpage: more than 200 jobs")
	}
	if len(jobs) > 0 {
		read := false
		for _, j := range jobs {
			if !j.Unreadable {
				read = true
			}
		}
		if !read {
			return nil, fmt.Errorf("careerpage: no listed job could be read")
		}
	}
	return jobs, nil
}

// Structured feeds can publish several complete roles on one page. Their
// anchors identify distinct postings, while crawl/board URLs remain anchor-free.
func careerPostingLink(base *url.URL, raw string) (string, error) {
	canonical, err := careerLink(base, raw, nil)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if ref.Fragment != "" {
		canonical += "#" + ref.EscapedFragment()
	}
	return canonical, nil
}

func careerLD(raw json.RawMessage, e CompanyEntry, fallback, location string) (Job, error) {
	var d struct {
		sitemapldjsonPosting
		URL          string `json:"url"`
		ValidThrough string `json:"validThrough"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return Job{}, err
	}
	if d.Title == "" || d.Description == "" {
		return Job{}, fmt.Errorf("careerpage: incomplete JobPosting")
	}
	loc := fallback
	if d.URL != "" {
		base, _ := url.Parse(fallback)
		var err error
		loc, err = careerPostingLink(base, d.URL)
		if err != nil {
			return Job{}, err
		}
	}
	deadline := careerDeadline(d.ValidThrough)
	if strings.TrimSpace(d.ValidThrough) != "" && deadline == nil {
		return Job{}, fmt.Errorf("careerpage: unreadable or ambiguous structured deadline")
	}
	removed := deadline != nil && !deadline.After(time.Now())
	return Job{ExternalID: careerIdentity(loc), URL: loc, Company: firstNonEmpty(d.HiringOrganization.Name, e.Company), Title: d.Title, Description: sanitizeHTML(d.Description), Location: firstNonEmpty(d.location(), location), Countries: d.countries(), EmploymentType: schemaEmploymentRaw(d.EmploymentType), Remote: strings.EqualFold(d.JobLocationType, "TELECOMMUTE"), PostedAt: parseRFC3339OrDate(d.DatePosted), ApplicationDeadline: deadline, Removed: removed}, nil
}

// Deadlines may be in the future; the posted-at parser deliberately rejects them.
func careerDeadline(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			if layout == "2006-01-02" {
				t = t.AddDate(0, 0, 1)
			}
			return &t
		}
	}

	// Some publishers emit numeric day/month/year instead of schema.org ISO dates.
	// Accept it only when both interpretations identify one calendar date.
	dayFirst, dayErr := time.Parse("02-01-2006", raw)
	monthFirst, monthErr := time.Parse("01-02-2006", raw)
	var calendar time.Time
	switch {
	case dayErr == nil && monthErr != nil:
		calendar = dayFirst
	case monthErr == nil && dayErr != nil:
		calendar = monthFirst
	case dayErr == nil && monthErr == nil && dayFirst.Equal(monthFirst):
		calendar = dayFirst
	default:
		return nil
	}
	calendar = calendar.AddDate(0, 0, 1)
	return &calendar
}

// A configured deadline must be observable and unambiguous. A changed date format
// fails the board instead of silently publishing a role with unknown expiry.
func careerHTMLDeadline(root *html.Node, cfg CareerPageConfig) (*time.Time, error) {
	nodes := careerNodes(root, cfg.Deadline)
	if len(nodes) == 0 && cfg.DeadlineOptional {
		return nil, nil
	}
	if len(nodes) != 1 {
		return nil, fmt.Errorf("deadline selector must match exactly one element")
	}
	raw := strings.Join(strings.Fields(firstNonEmpty(Attr(nodes[0], "datetime"), textContent(nodes[0]))), " ")
	for _, label := range []string{"Application deadline:", "Deadline:"} {
		if len(raw) >= len(label) && strings.EqualFold(raw[:len(label)], label) {
			raw = strings.TrimSpace(raw[len(label):])
			break
		}
	}
	format := cfg.DeadlineFormat
	if format == "" || format == "iso" {
		if at, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return &at, nil
		}
	}
	layout := "2006-01-02"
	switch format {
	case "day_month_year":
		layout = "02/01/2006"
	case "day_month_name_year":
		layout = "2 January, 2006"
	}
	zone := time.UTC
	if cfg.DeadlineTimezone != "" {
		var err error
		zone, err = time.LoadLocation(cfg.DeadlineTimezone)
		if err != nil {
			return nil, err
		}
	}
	at, err := time.ParseInLocation(layout, raw, zone)
	if format == "english_date" {
		at, err = careerEnglishDate(raw, zone)
	}
	if err != nil {
		return nil, fmt.Errorf("unreadable deadline")
	}
	// Date-only advertisements accept applications for the whole stated day.
	at = at.AddDate(0, 0, 1)
	return &at, nil
}

var careerOrdinalDay = regexp.MustCompile(`(?i)\b([0-9]{1,2})(st|nd|rd|th)\b`)

// English month names make day-first and month-first advertisements unambiguous.
// Numeric dates and extra text still require another explicitly chosen format.
func careerEnglishDate(raw string, zone *time.Location) (time.Time, error) {
	raw = strings.Join(strings.Fields(strings.ReplaceAll(raw, ",", " ")), " ")
	raw = careerOrdinalDay.ReplaceAllString(raw, "$1")
	for _, layout := range []string{"2 January 2006", "2 Jan 2006", "January 2 2006", "Jan 2 2006"} {
		if at, err := time.ParseInLocation(layout, raw, zone); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("unreadable English deadline")
}

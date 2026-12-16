package companycareer

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/normalize"
	"github.com/strelov1/freehire/internal/ingest/atsboard"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/job/jobderive"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

// DiscoveryEvidence records observations, not untrusted upstream error bodies.
type DiscoveryEvidence struct {
	Visited    []string `json:"visited"`
	HiringURLs []string `json:"hiring_urls"`
	Input      *Input   `json:"input,omitempty"`
	Active     int      `json:"active"`
	Closed     int      `json:"closed"`
	Checks     []string `json:"checks"`
}

type discoveryFetcher interface {
	GetHTMLResolved(context.Context, string) (*html.Node, string, error)
}

type Discoverer struct {
	Service *Service
	HTTP    discoveryFetcher
}

func NewDiscoverer() *Discoverer { return &Discoverer{Service: New(nil), HTTP: sources.NewClient()} }

func discoveryDomain(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	d, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	return d
}

func discoveryURL(raw string) string {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Scheme == "http" {
		u.Scheme = "https"
		raw = u.String()
	}
	canonical, err := sources.CareerPageURL(raw)
	if err != nil {
		return ""
	}
	for _, host := range []string{"linkedin.com", "facebook.com", "fb.com", "github.com", "google.com", "youtube.com", "clutch.co", "goodfirms.co", "crunchbase.com", "bdjobs.com", "basis.org.bd"} {
		if discoveryDomain(canonical) == host {
			return ""
		}
	}
	return canonical
}

func hiringLink(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '-' || r == '_' }) {
		switch part {
		case "career", "careers", "job", "jobs", "vacancies", "vacancy", "openings", "positions":
			return true
		}
	}
	return false
}

func pageLinks(doc *html.Node, base string) []string {
	var links []string
	u, _ := url.Parse(base)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "a" || n.Data == "iframe") {
			for _, a := range n.Attr {
				if (n.Data == "a" && a.Key == "href") || (n.Data == "iframe" && a.Key == "src") {
					v, err := url.Parse(a.Val)
					if err == nil {
						if s := discoveryURL(u.ResolveReference(v).String()); s != "" {
							links = append(links, s)
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	sort.Strings(links)
	return compactLinks(links)
}

func compactLinks(in []string) []string {
	out := []string{}
	for _, s := range in {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

func brandedPage(doc *html.Node, company string) bool {
	slug := normalize.CompanySlug(company)
	if len(slug) < 3 {
		return false
	}
	found := false
	var text func(*html.Node) string
	text = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var s string
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			s += " " + text(c)
		}
		return s
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.Data == "title" || n.Data == "h1") {
			v := "-" + normalize.CompanySlug(text(n)) + "-"
			if strings.Contains(v, "-"+slug+"-") {
				found = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found
}

// Discover follows observed hiring links only. It never guesses an ATS tenant,
// invents selectors, accepts a name collision, or approves an empty template.
func (d *Discoverer) Discover(ctx context.Context, company string, inputs []string) (DiscoveryEvidence, Preview, string) {
	e := DiscoveryEvidence{Visited: []string{}, HiringURLs: []string{}, Checks: []string{}}
	var empty Preview
	domains := map[string]bool{}
	seeds := []string{}
	for _, raw := range inputs {
		u := discoveryURL(raw)
		if u != "" {
			domains[discoveryDomain(u)] = true
			seeds = append(seeds, u)
		}
	}
	if len(domains) != 1 {
		return e, empty, "missing_or_conflicting_websites"
	}
	sort.Strings(seeds)
	seeds = compactLinks(seeds)
	if len(seeds) > 5 {
		return e, empty, "too_many_entry_urls"
	}
	domain := discoveryDomain(seeds[0])
	queue := append([]string{}, seeds...)
	visited := map[string]bool{}
	redirects := map[string]string{}
	observedURL := func(raw string) string {
		for range 8 {
			next, ok := redirects[raw]
			if !ok || next == raw {
				break
			}
			raw = next
		}
		return raw
	}
	branded := false
	successfulPages := 0
	hiring := []string{}
	for len(queue) > 0 && len(e.Visited) < 8 {
		raw := queue[0]
		queue = queue[1:]
		if visited[raw] {
			continue
		}
		visited[raw] = true
		e.Visited = append(e.Visited, raw)
		doc, final, err := d.HTTP.GetHTMLResolved(ctx, raw)
		if err != nil {
			continue
		}
		if discoveryDomain(final) != domain {
			return e, empty, "unverified_redirect_domain"
		}
		redirects[raw] = final
		visited[final] = true
		successfulPages++
		branded = branded || brandedPage(doc, company)
		if hiringLink(final) {
			hiring = append(hiring, final)
		}
		if _, _, _, ok := atsboard.Recognize(raw); ok {
			hiring = append(hiring, raw)
		}
		for _, link := range pageLinks(doc, final) {
			if provider, _, _, ok := atsboard.Recognize(link); ok && provider != "" {
				hiring = append(hiring, link)
			} else if discoveryDomain(link) == domain && hiringLink(link) && !visited[link] && len(queue) < 12 {
				queue = append(queue, link)
			}
		}
	}
	for i := range hiring {
		hiring[i] = observedURL(hiring[i])
	}
	sort.Strings(hiring)
	hiring = compactLinks(hiring)
	e.HiringURLs = hiring
	if successfulPages == 0 {
		return e, empty, "website_unreachable"
	}
	if !branded {
		return e, empty, "employer_identity_needs_review"
	}
	e.Checks = append(e.Checks, "company_name_on_title_or_heading", "one_input_domain", "observed_hiring_links_only")
	// Prefer an observed native board, but never silently choose between tenants.
	native := map[string]string{}
	for _, link := range hiring {
		if p, b, r, ok := atsboard.Recognize(link); ok {
			native[p+":"+b+":"+r] = link
		}
	}
	targets := hiring
	if len(native) > 1 {
		return e, empty, "multiple_native_boards"
	}
	if len(native) == 1 {
		targets = []string{}
		for _, link := range native {
			targets = append(targets, link)
		}
	}
	sort.SliceStable(targets, func(i, j int) bool {
		a, _ := url.Parse(targets[i])
		b, _ := url.Parse(targets[j])
		return strings.Count(strings.Trim(a.Path, "/"), "/") < strings.Count(strings.Trim(b.Path, "/"), "/")
	})
	coveredRoles := map[string]bool{}
	var approved *Preview
	var approvedInput *Input
	var rejectedReason string
	for i, raw := range targets {
		if coveredRoles[raw] {
			continue
		}
		if i >= 8 {
			break
		}
		if len(native) == 0 && !discoveryListing(raw) {
			if rejectedReason == "" {
				rejectedReason = "posting_detail_is_not_company_listing"
			}
			continue
		}
		if len(native) > 0 {
			doc, final, err := d.HTTP.GetHTMLResolved(ctx, raw)
			if err != nil || !nativeIdentityMatches(raw, final) || !brandedPage(doc, company) {
				rejectedReason = "native_employer_identity_needs_review"
				continue
			}
		}
		in := Input{Company: company, URL: raw}
		p, jobs, err := d.Service.preview(ctx, in)
		if err != nil {
			rejectedReason = "unsupported_or_incomplete_feed"
			continue
		}
		if len(native) > 0 {
			provider, board, region, _ := atsboard.Recognize(raw)
			if p.Entry.Provider != provider || p.Entry.Board != board || p.Entry.Region != region {
				rejectedReason = "native_board_identity_needs_review"
				continue
			}
		}
		if p.Provider != "careerpage" && len(native) == 0 {
			rejectedReason = "embedded_board_needs_observed_link"
			continue
		}
		if reason := automaticJobChecks(company, jobs, time.Now()); reason != "" {
			rejectedReason = reason
			continue
		}
		// The generic feed must account for observed job links, not just one JSON record.
		if p.Provider == "careerpage" {
			doc, final, err := d.HTTP.GetHTMLResolved(ctx, raw)
			if err != nil || final != raw {
				rejectedReason = "listing_recheck_failed"
				continue
			}
			if reason := listingInventoryProblem(doc, raw, jobs); reason != "" {
				rejectedReason = reason
				continue
			}
			known := map[string]bool{}
			for _, j := range jobs {
				u, _ := sources.CareerPageURL(j.URL)
				known[u] = true
			}
			unknown := false
			for _, link := range pageLinks(doc, raw) {
				link = observedURL(link)
				if discoveryDomain(link) == domain && hiringLink(link) && link != raw && !known[link] {
					unknown = true
				}
			}
			if unknown {
				rejectedReason = "inventory_links_need_review"
				continue
			}
		}
		if approved != nil && (approved.Provider != p.Provider || approved.Board != p.Board) {
			return e, empty, "multiple_verified_boards"
		}
		for _, j := range jobs {
			u, _ := sources.CareerPageURL(j.URL)
			coveredRoles[u] = true
		}
		copyPreview, copyInput := p, in
		approved = &copyPreview
		approvedInput = &copyInput
	}
	if approved == nil {
		if rejectedReason == "" {
			rejectedReason = "no_supported_hiring_feed"
		}
		return e, empty, rejectedReason
	}
	e.Input = approvedInput
	e.Active = approved.Active
	e.Closed = approved.Closed
	e.Checks = append(e.Checks, "complete_classified_roles", "matching_employer_names", "nonempty_proven_template", "published_dates_preserved", "stable_unique_posting_ids")
	return e, *approved, ""
}

func automaticJobChecks(company string, jobs []sources.Job, now time.Time) string {
	if len(jobs) == 0 {
		return "empty_template_needs_review"
	}
	if len(jobs) > 200 {
		return "large_inventory_needs_review"
	}
	seenIDs := map[string]bool{}
	for _, j := range jobs {
		if strings.TrimSpace(j.ExternalID) == "" || len(j.ExternalID) > 2048 || seenIDs[j.ExternalID] {
			return "missing_or_duplicate_posting_identity"
		}
		seenIDs[j.ExternalID] = true
		if _, err := sources.CareerPageURL(j.URL); err != nil {
			return "invalid_posting_url"
		}
		if normalize.CompanySlug(j.Company) != normalize.CompanySlug(company) {
			return "role_employer_mismatch"
		}
		if j.Removed {
			continue
		}
		if j.Unreadable || len(j.Description) < 400 || len(strings.Fields(j.Description)) < 60 || j.URL == "" || j.Title == "" {
			return "incomplete_role_details"
		}
		if j.ApplicationDeadline != nil && !j.ApplicationDeadline.After(now) {
			return "expired_role_not_marked_closed"
		}
		if j.PostedAt != nil && j.PostedAt.After(now.Add(24*time.Hour)) {
			return "future_publication_date"
		}
		derived := jobderive.Derive(jobderive.Input{Title: j.Title, Company: j.Company, Location: j.Location, Description: j.Description, Category: j.Category, IsTechHint: j.IsTechHint, Countries: j.Countries, WorkMode: j.WorkMode})
		if derived.Category == "" {
			return "unclassified_role"
		}
	}
	return ""
}

// Native redirects may change presentation, but cannot silently select another tenant/region.
func nativeIdentityMatches(raw, final string) bool {
	p, b, r, ok := atsboard.Recognize(raw)
	fp, fb, fr, fok := atsboard.Recognize(final)
	return ok && fok && p == fp && b == fb && r == fr
}

// A detail page's valid JobPosting is not evidence of a complete company board.
func discoveryListing(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.RawQuery != "" {
		return false
	}
	parts := strings.Split(strings.Trim(strings.ToLower(u.Path), "/"), "/")
	leaf := parts[len(parts)-1]
	for _, ext := range []string{".html", ".php", ".aspx"} {
		leaf = strings.TrimSuffix(leaf, ext)
	}
	switch leaf {
	case "career", "careers", "jobs", "job", "vacancy", "vacancies", "openings", "positions", "job-openings", "open-positions", "career-opportunities", "job-opportunities", "opportunities", "join-us", "join-our-team", "work-with-us", "job-listing", "job-listings", "available-jobs", "all-jobs", "current-openings", "open-roles":
		return true
	}
	return false
}

// A schema record alone does not prove the visible list is complete. Buttons and
// closed badges can identify roles even when the site exposes no detail href.
func listingInventoryProblem(doc *html.Node, base string, jobs []sources.Job) string {
	titles := map[string]bool{}
	links := map[string]bool{}
	for _, j := range jobs {
		titles[candidateNameKey(j.Title)] = true
		u, _ := sources.CareerPageURL(j.URL)
		links[u] = true
	}
	visibleRoles := map[string]bool{}
	actions := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if hiddenDiscoveryNode(n) {
			return
		}
		if n.Type == html.ElementNode {
			text := strings.ToLower(strings.Join(strings.Fields(discoveryNodeText(n)), " "))
			if (n.Data == "button" || n.Data == "a" || n.Data == "span") && jobActionText(text) {
				childAction := false
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && jobActionText(strings.ToLower(strings.Join(strings.Fields(discoveryNodeText(c)), " "))) {
						childAction = true
					}
				}
				if !childAction {
					actions++
				}
			}
			if n.Data == "h2" || n.Data == "h3" || n.Data == "h4" {
				key := candidateNameKey(discoveryNodeText(n))
				switch key {
				case "currentopenings", "openpositions", "openroles", "currentvacancies", "jobopenings", "careers", "joinourteam", "opportunities", "workwithus":
					key = ""
				}
				for parent, depth := n.Parent, 0; key != "" && parent != nil && depth < 5; parent, depth = parent.Parent, depth+1 {
					if discoveryHeadingCount(parent) > 1 {
						break
					}
					content := strings.ToLower(strings.Join(strings.Fields(discoveryNodeText(parent)), " "))
					for _, marker := range []string{"now closed", "applications closed", "application closed", "position closed", "apply now", "apply for this", "view job", "view role", "view opening", "আবেদন বন্ধ"} {
						if strings.Contains(content, marker) {
							visibleRoles[key] = true
							break
						}
					}
					if visibleRoles[key] {
						break
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if actions > len(jobs) {
		return "listing_action_count_exceeds_feed"
	}
	for title := range visibleRoles {
		if !titles[title] {
			return "unaccounted_role_cards"
		}
	}
	linked := false
	for _, link := range pageLinks(doc, base) {
		if link != base && links[link] {
			linked = true
		}
	}
	if !linked && len(visibleRoles) == 0 {
		return "unproven_listing_inventory"
	}
	return ""
}

func hiddenDiscoveryNode(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if n.Data == "script" || n.Data == "style" || n.Data == "noscript" {
		return true
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" || (a.Key == "aria-hidden" && a.Val == "true") {
			return true
		}
	}
	return false
}
func discoveryNodeText(n *html.Node) string {
	if hiddenDiscoveryNode(n) {
		return ""
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var result strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		result.WriteString(discoveryNodeText(c))
		result.WriteByte(' ')
	}
	return result.String()
}
func discoveryHeadingCount(n *html.Node) int {
	if hiddenDiscoveryNode(n) {
		return 0
	}
	count := 0
	if n.Type == html.ElementNode && (n.Data == "h1" || n.Data == "h2" || n.Data == "h3" || n.Data == "h4") {
		count++
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		count += discoveryHeadingCount(c)
		if count > 1 {
			return count
		}
	}
	return count
}
func jobActionText(s string) bool {
	switch s {
	case "now closed", "applications closed", "application closed", "position closed", "apply now", "view job", "view role", "view opening", "আবেদন বন্ধ":
		return true
	}
	return strings.HasPrefix(s, "apply for this ")
}

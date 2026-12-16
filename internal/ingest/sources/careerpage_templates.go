package sources

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const careerStructuredLinks = `a[href*="/job/"],a[href*="/jobs/"],a[href*="/career/"],a[href*="/careers/"],a[href*="/job-openings/"],a[href*="/openings/"],a[href*="/positions/"],a[href*="/vacancies/"],a[href*="/vacancy/"],a[href*="/roles/"]`
const careerAWSMLinks = `.awsm-job-listing-item a.awsm-job-item,.awsm-job-listing-item .awsm-job-post-title a,.awsm-job-listing-item a.awsm-job-more`

// WordPress Job Openings publishes the same cards in list/grid layouts. Its
// data-listings bound is a page size, not a total: saturation stays unproven.
// Other career layouts retain the shared JobPosting detail decoder.
func careerTemplateLinks(root *html.Node) (string, error) {
	listings := careerNodes(root, ".awsm-job-listings")
	if len(listings) == 0 {
		return careerStructuredLinks, nil
	}
	if len(listings) != 1 {
		return "", fmt.Errorf("careerpage: ambiguous WordPress job inventories")
	}
	limit, err := strconv.Atoi(Attr(listings[0], "data-listings"))
	cards := careerNodes(listings[0], ".awsm-job-listing-item")
	if err != nil || limit < 1 || limit > 200 || len(cards) >= limit {
		return "", fmt.Errorf("careerpage: WordPress listing cap or unknown page size")
	}
	for _, card := range cards {
		if len(careerNodes(card, `a.awsm-job-item,.awsm-job-post-title a,a.awsm-job-more`)) == 0 {
			return "", fmt.Errorf("careerpage: WordPress role card lacks a posting link")
		}
	}
	return careerAWSMLinks, nil
}
func careerHasClass(n *html.Node, name string) bool {
	for _, s := range strings.Fields(Attr(n, "class")) {
		if s == name {
			return true
		}
	}
	return false
}

// A source-authored expired card is sufficient to mark a role removed even when
// its old detail page no longer publishes JobPosting. It never becomes an open ad.
func careerExpiredAWSMCard(n *html.Node) (string, bool) {
	for p := n; p != nil; p = p.Parent {
		if !careerHasClass(p, "awsm-job-listing-item") {
			continue
		}
		if !careerHasClass(p, "awsm-job-expired-item") {
			return "", false
		}
		for outer := p.Parent; outer != nil; outer = outer.Parent {
			if careerHasClass(outer, "awsm-job-listings") {
				return careerText(p, ".awsm-job-post-title"), true
			}
		}
		return "", false
	}
	return "", false
}
func careerTemplateNext(root *html.Node) (string, error) {
	if len(careerNodes(root, `.awsm-load-more-main,.awsm-job-load-more,.awsm-b-load-more-main,button.load-more,a.load-more,[data-load-more]`)) > 0 {
		return "", fmt.Errorf("careerpage: unverified JavaScript pagination")
	}
	return `a[rel~="next"],.pagination a.next`, nil
}

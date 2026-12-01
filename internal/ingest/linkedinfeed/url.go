// Package linkedinfeed collects public company and group vacancy posts.
package linkedinfeed

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var companyPath = regexp.MustCompile(`^/company/([a-zA-Z0-9][a-zA-Z0-9-]{0,99})(?:/posts)?/?$`)
var groupPath = regexp.MustCompile(`^/groups/([1-9][0-9]{0,18})/?$`)

// NormalizeURL only accepts LinkedIn company feeds and groups. Fetch targets
// are constructed from validated identifiers, never from an arbitrary host.
func NormalizeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawPath != "" {
		return "", fmt.Errorf("use an HTTPS LinkedIn company or group URL")
	}
	host := strings.ToLower(u.Hostname())
	if host != "linkedin.com" && host != "www.linkedin.com" && host != "bd.linkedin.com" {
		return "", fmt.Errorf("use a LinkedIn company or group URL")
	}
	if m := companyPath.FindStringSubmatch(u.Path); m != nil {
		return "https://www.linkedin.com/company/" + strings.ToLower(m[1]) + "/posts/", nil
	}
	if m := groupPath.FindStringSubmatch(u.Path); m != nil {
		return "https://www.linkedin.com/groups/" + m[1] + "/", nil
	}
	return "", fmt.Errorf("use a company page, company posts page, or group URL")
}

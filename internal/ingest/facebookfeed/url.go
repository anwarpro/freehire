package facebookfeed

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var groupPath = regexp.MustCompile(`^/groups/([a-zA-Z0-9][a-zA-Z0-9._-]{0,149})/?$`)
var postPath = regexp.MustCompile(`^/groups/([a-zA-Z0-9][a-zA-Z0-9._-]{0,149})/(?:posts|permalink)/([1-9][0-9]{0,29})/?$`)

func facebookURL(raw string) (*url.URL, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || len(raw) > 500 || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawPath != "" {
		return nil, fmt.Errorf("use an HTTPS Facebook group URL")
	}
	switch strings.ToLower(u.Hostname()) {
	case "facebook.com", "www.facebook.com", "m.facebook.com":
	default:
		return nil, fmt.Errorf("use a facebook.com group URL")
	}
	return u, nil
}
func NormalizeURL(raw string) (string, error) {
	u, e := facebookURL(raw)
	if e != nil {
		return "", e
	}
	m := groupPath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", fmt.Errorf("use https://www.facebook.com/groups/group-name/ or a numeric group ID")
	}
	return "https://www.facebook.com/groups/" + strings.ToLower(m[1]) + "/", nil
}
func postIdentity(raw string) (group, id, canonical string, err error) {
	u, e := facebookURL(raw)
	if e != nil {
		return "", "", "", e
	}
	m := postPath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", "", "", fmt.Errorf("Apify returned an invalid Facebook group post URL")
	}
	return strings.ToLower(m[1]), m[2], "https://www.facebook.com/groups/" + strings.ToLower(m[1]) + "/posts/" + m[2] + "/", nil
}

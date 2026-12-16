package facebookfeed

import (
	"encoding/json"
	"strings"
	"testing"
)

const target = "https://www.facebook.com/groups/findwebdeveloperbd/"

func TestNormalizeGroupURLs(t *testing.T) {
	for _, raw := range []string{target, "https://m.facebook.com/groups/FindWebDeveloperBD?ref=share", "https://facebook.com/groups/findwebdeveloperbd/#about"} {
		got, err := NormalizeURL(raw)
		if err != nil || got != target {
			t.Fatalf("%q: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"http://facebook.com/groups/test", "https://facebook.com.evil.test/groups/test", "https://facebook.com@evil.test/groups/test", "https://facebook.com:443/groups/test", "https://facebook.com/groups/test/posts/123", "https://facebook.com/groups/test%2Fother/", "https://facebook.com/company/test", "javascript:alert(1)"} {
		if _, err := NormalizeURL(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
func TestFacebookConfigIgnoresOutboundCredentials(t *testing.T) {
	t.Setenv("APIFY_TOKEN", "must-remain-linkedin-only")
	t.Setenv("FACEBOOK_APIFY_ENABLED", "true")
	t.Setenv("FACEBOOK_APIFY_MAX_CHARGE_USD", "invalid-legacy-setting")
	c, err := LoadConfig()
	if err != nil || c.Provider != "external" || c.Configured || c.MaxChargeUSD != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "must-remain-linkedin-only") {
		t.Fatal("outbound credential leaked")
	}
}

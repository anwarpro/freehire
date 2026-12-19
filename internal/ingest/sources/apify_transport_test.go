package sources

import (
	"strings"
	"testing"
)

func TestPaidJobURLsAndDescriptions(t *testing.T) {
	if apifyApplicationURL("javascript:alert(1)") != "" || apifyApplicationURL("https://name:secret@example.com/job") != "" {
		t.Fatal("unsafe application link accepted")
	}
	if got := apifyApplicationURL("https://example.com/job?id=1&utm_source=google#apply"); got != "https://example.com/job?id=1" {
		t.Fatal(got)
	}
	if !apifyJobHost("https://www.indeed.com/viewjob?jk=test", "indeed.com") || apifyJobHost("https://indeed.com.attacker.invalid/job", "indeed.com") {
		t.Fatal("source host validation")
	}
	if got := apifyJobBody("", "<script>untrusted text</script>\nDetails"); strings.Contains(got, "<script>") || !strings.Contains(got, "&lt;script&gt;") {
		t.Fatal(got)
	}
	if apifyJobBody("<p> </p>", "") != "" {
		t.Fatal("empty body accepted")
	}
	t.Setenv("TEST_PAID_JOB_SETTING", "bad\ninput")
	if _, err := jobSearchSetting("TEST_PAID_JOB_SETTING", "default"); err == nil {
		t.Fatal("multiline query accepted")
	}
}

package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestGlassdoorReviewedSnapshotGuards(t *testing.T) {
	var rows []glassdoorRow
	if err := json.Unmarshal([]byte(glassdoorFixture), &rows); err != nil {
		t.Fatal(err)
	}
	original, err := parseGlassdoorRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(original[0].Description))
	review := glassdoorReview{Provider: "Example Ltd", Display: "Example", ExpectedDescriptionSHA256: hex.EncodeToString(sum[:]), Description: "<p>Build Go APIs. Eight years required.</p><script>bad()</script>"}
	reviews := map[string]glassdoorReview{rows[0].ID: review}
	jobs, err := parseGlassdoorRowsReviewed(rows, reviews)
	if err != nil || jobs[0].Company != "Example" || !strings.Contains(jobs[0].Description, "Eight years") || strings.Contains(jobs[0].Description, "<script") {
		t.Fatalf("reviewed result=%+v err=%v", jobs, err)
	}
	rows[0].HTML = "<p>New source revision.</p>"
	jobs, err = parseGlassdoorRowsReviewed(rows, reviews)
	if err != nil || !strings.Contains(jobs[0].Description, "New source revision") {
		t.Fatalf("review masked a new source body: %+v %v", jobs, err)
	}
	rows[0].Company.Name = "Another company"
	jobs, err = parseGlassdoorRowsReviewed(rows, reviews)
	if err != nil || jobs[0].Company != "Another company" {
		t.Fatalf("review followed another employer: %+v %v", jobs, err)
	}
	rows[0].HTML = ""
	rows[0].Text = ""
	if _, err = parseGlassdoorRowsReviewed(rows, reviews); err == nil {
		t.Fatal("review must not fabricate a readable posting from missing source content")
	}
}

func TestGlassdoorReviewConfigurationBounds(t *testing.T) {
	for _, raw := range []string{`broken`, `{"bad":{"provider":"A","display":"B"}}`, `{"42":{"provider":"A","display":""}}`, `{"42":{"provider":"A","display":"B","description":"<p>Body</p>"}}`, `{"42":{"provider":"A","display":"B","expected_description_sha256":"abcd"}}`, strings.Repeat(" ", 65537)} {
		if _, err := glassdoorReviews(raw); err == nil {
			t.Fatalf("invalid configuration accepted: %.80s", raw)
		}
	}
	if _, err := glassdoorReviews(`{"42":{"provider":"A","display":"B"}}`); err != nil {
		t.Fatal(err)
	}
}

func TestGlassdoorInvalidReviewStopsBeforePaidRequest(t *testing.T) {
	t.Setenv("GLASSDOOR_POSTING_OVERRIDES", "invalid")
	s := glassdoor{} // A network attempt would panic on its nil transport.
	if _, err := s.Fetch(context.Background(), CompanyEntry{}); err == nil {
		t.Fatal("invalid review was not rejected before paid transport")
	}
}

package jobdedup

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
)

func TestATIRepostsCollapseIntoTwoVacancies(t *testing.T) {
	raw, err := os.ReadFile("testdata/ati.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID                 int64
		Title, Description string
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	f := &fakeFuzzyQuerier{bodies: map[int64]string{}}
	for _, r := range rows {
		f.titles = append(f.titles, db.FuzzyDedupCandidateTitlesForCompanyRow{ID: r.ID, Title: r.Title})
		f.bodies[r.ID] = r.Description
	}
	if _, err := ReconcileCompany(context.Background(), f, "ati"); err != nil {
		t.Fatal(err)
	}
	if len(f.got.Ids) != 8 {
		t.Fatalf("merged %d copies, want 8 (two surviving roles): %+v", len(f.got.Ids), f.got)
	}
	for i, id := range f.got.Ids {
		want := int64(1272256)
		if strings.HasPrefix(f.bodies[id], "<p>Company") {
			t.Fatalf("original marked duplicate: %d", id)
		}
		for _, r := range rows {
			if r.ID == id && strings.HasPrefix(r.Title, "Junior") {
				want = 1272255
			}
		}
		if f.got.Canons[i] != want {
			t.Errorf("copy %d points to %d, want %d", id, f.got.Canons[i], want)
		}
	}
}

func TestApplicationExcerptRequiresIndependentEvidence(t *testing.T) {
	// Retain enough distinctive terms for the containment rule, but add sufficient
	// original-only text that the existing Jaccard rule cannot decide this pair.
	excerpt := bodyA + " Apply to career@example.org. Required experience: 3 years."
	full := excerpt + " " + bodyB
	makePosting := func(body string) fuzzyPosting {
		p := posting(1, body)
		p.Description = body
		p.Title = "Backend Engineer"
		return p
	}
	a, b := makePosting(full), makePosting(excerpt)
	if !sameApplicationExcerpt(a, b) {
		t.Fatal("substantial excerpt with matching mailbox should match")
	}
	cases := map[string]fuzzyPosting{
		"different mailbox":    makePosting(strings.ReplaceAll(excerpt, "career@example.org", "jobs@other.org")),
		"missing mailbox":      makePosting(strings.ReplaceAll(excerpt, "career@example.org", "")),
		"different experience": makePosting(strings.ReplaceAll(excerpt, "3 years", "5 years")),
		"short boilerplate":    makePosting("Apply to career@example.org. Build software."),
		"unrelated work":       makePosting(bodyB + " Apply to career@example.org."),
	}
	differentTitle := b
	differentTitle.Title = "Backend Engineer - Payments"
	cases["different full title"] = differentTitle
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if sameApplicationExcerpt(a, c) {
				t.Fatal("distinct or insufficient evidence merged")
			}
		})
	}
}

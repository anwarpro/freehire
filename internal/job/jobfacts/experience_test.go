package jobfacts

import "testing"

func TestExperienceExcludesAgeAndKeepsStatedRange(t *testing.T) {
	cases := []struct {
		name, body string
		min, max   int
	}{
		{"Data Edge stored body has age only", "<h2>Requirements</h2><ul><li>Age 20 to 32 years</li></ul>", -1, -1},
		{"separate native experience", "<h2>Experience</h2><ul><li>2 to 4 years</li></ul><h2>Requirements</h2><li>Age 20 to 32 years</li>", 2, 4},
		{"age prefix minimum", "Age: at least 20 years. Experience: 2–4 years.", 2, 4},
		{"age prefix alone", "Age limit 20–32 years", -1, -1},
		{"age heading", "<h2>Age requirement</h2><p>20 to 32 years</p>", -1, -1},
		{"same line", "Age 20–32 years, experience 2–4 years.", 2, 4},
		{"aged between", "Candidates aged between 20 and 32 years; 2–4 years of experience.", 2, 4},
		{"suffix age range", "Candidates must be 20–32 years old. 2–4 years experience.", 2, 4},
		{"markup splits words", "<p>Age <strong>20 to 32</strong> years</p><p><b>2</b> to <strong>4</strong>&nbsp;years experience</p>", 2, 4},
		{"genuine twenty years", "20+ years of engineering experience required.", 20, -1},
		{"range ceiling conflicts", "2–4 years of Go and 2–6 years of SQL.", 2, -1},
		{"range and same floor", "2–4 years experience. 2 years of Go.", 2, -1},
		{"different floor", "5–7 years leadership and 2 years of Go.", 2, -1},
		{"preferred ignored", "<h2>Required</h2>2–4 years experience<h2>Nice to have</h2>1 year Kubernetes", 2, 4},
		{"script ignored", "<script>var experience='1 year';</script><p>2–4 years engineering</p>", 2, 4},
		{"link attributes ignored", "<a href='/20-years'>Requirements</a>: 2–4 years engineering", 2, 4},
		{"zero not age", "No prior experience required. Age 20 to 32 years.", 0, -1},
		{"malformed reversed range", "4–2 years experience", -1, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lo, hi := ExperienceYears(c.body)
			check := func(name string, got *int, want int) {
				t.Helper()
				if want < 0 {
					if got != nil {
						t.Fatalf("%s=%d, want unknown", name, *got)
					}
					return
				}
				if got == nil || *got != want {
					t.Fatalf("%s=%v, want %d", name, got, want)
				}
			}
			check("minimum", lo, c.min)
			check("maximum", hi, c.max)
		})
	}
}

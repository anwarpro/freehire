package jobdedup

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/strelov1/freehire/internal/dict/location"

	"github.com/strelov1/freehire/internal/job/jobfacts"
	"github.com/strelov1/freehire/internal/job/jobhash"
	"github.com/strelov1/freehire/internal/platform/db"
)

const (
	// fuzzyThreshold is the word overlap two descriptions need before they count as the same
	// posting. The spike put per-city variants of one role at 0.95–1.00 and genuinely distinct
	// roles in the same bucket at or below 0.5, so anything inside that gap behaves identically;
	// 0.9 sits plainly inside it rather than being tuned to one sample.
	fuzzyThreshold = 0.9

	// fuzzyMaxBucket is the largest bucket this pass will read. Measured on prod, eleven buckets
	// hold more than a thousand postings each and account for 92% of all pairwise work — and they
	// are generic-title-by-location (one retailer's "customer service associate i" spans 16 745
	// stores), exactly the shape that must NOT collapse. Skipping them removes 97% of the cost and
	// 0.05% of the buckets, which is why this pass needs no MinHash or LSH.
	fuzzyMaxBucket = 200
)

// fuzzyDedupQuerier is the slice of the store this pass needs, named so the pass can be read
// (and faked) without the full generated querier.
type fuzzyDedupQuerier interface {
	FuzzyDedupCandidateTitlesForCompany(ctx context.Context, company string) ([]db.FuzzyDedupCandidateTitlesForCompanyRow, error)
	GetJobDescriptionsByIDs(ctx context.Context, ids []int64) ([]db.GetJobDescriptionsByIDsRow, error)
	MarkFuzzyDuplicatesForCompany(ctx context.Context, arg db.MarkFuzzyDuplicatesForCompanyParams) (int64, error)
}

// ReconcileCompany refreshes fuzzy duplicate markers for one employer, preserving
// source rows and queueing removals/releases through the existing owned marker.
func ReconcileCompany(ctx context.Context, q fuzzyDedupQuerier, company string) (int64, error) {
	if company == "" {
		return 0, nil
	}
	titles, err := q.FuzzyDedupCandidateTitlesForCompany(ctx, company)
	if err != nil {
		return 0, err
	}
	judged, comparable := bucketByRole(titles)
	if len(judged) == 0 {
		return 0, nil
	}

	// Descriptions are loaded only for the buckets worth COMPARING. The rest of `judged` is
	// rows that cannot cluster (a bucket of one, a title that normalizes to nothing), and the
	// verdict on those is "no cluster" without reading a byte of body.
	var ids []int64
	for _, bucketIDs := range comparable {
		ids = append(ids, bucketIDs...)
	}
	postingsByID := make(map[int64]fuzzyPosting, len(ids))
	fullTitles := make(map[int64]string, len(titles))
	for _, row := range titles {
		fullTitles[row.ID] = strings.ToLower(strings.Join(strings.Fields(row.Title), " "))
	}
	if len(ids) > 0 {
		descriptions, err := q.GetJobDescriptionsByIDs(ctx, ids)
		if err != nil {
			return 0, err
		}
		for _, row := range descriptions {
			postingsByID[row.ID] = newFuzzyPosting(row.ID, fullTitles[row.ID], row.Description)
		}
	}

	var moveIDs, canons []int64
	for _, bucketIDs := range comparable {
		postings := make([]fuzzyPosting, 0, len(bucketIDs))
		for _, id := range bucketIDs {
			postings = append(postings, postingsByID[id])
		}
		for id, canon := range clusterBucket(postings, fuzzyThreshold) {
			moveIDs = append(moveIDs, id)
			canons = append(canons, canon)
		}
	}
	// Sent even when nothing clustered: `judged` carries the RELEASES. A run that collapses
	// nothing still has to clear the markers whose clusters have since dissolved, which is the
	// only thing that ever frees a row this pass hid.
	return q.MarkFuzzyDuplicatesForCompany(ctx, db.MarkFuzzyDuplicatesForCompanyParams{
		Candidates: judged,
		Ids:        moveIDs,
		Canons:     canons,
		Company:    company,
	})
}

// fuzzyPosting is one open canonical posting inside a (company, title) bucket.
type fuzzyPosting struct {
	ID            int64
	Signature     map[string]struct{}
	ExperienceMin *int
	Mailboxes     map[string]bool
	Title         string
}

// bucketByRole groups one company's open unclaimed postings by normalized title and splits them
// into the two sets the marker write needs.
//
//   - judged: every row this pass reaches a verdict on. A row here with no assignment is
//     RELEASED, so the set has to be exactly what the pass is willing to decide.
//   - comparable: the buckets worth loading descriptions for — more than one member, and no
//     more than fuzzyMaxBucket of them.
//
// The difference between them is the difference between "no cluster" and "not judged", and
// getting it wrong is destructive in one direction. A bucket OVER the cap is not judged: the cap
// is a cost heuristic (eleven buckets on prod hold 92% of all pairwise work), so treating its
// members as unclustered would un-collapse the largest groups in the catalogue on a decision
// about compute. A bucket UNDER two, or a title that normalizes to nothing, IS judged — such a
// row cannot cluster with anyone, and saying so is what frees a marker whose canon has closed.
//
// A title suffix is discarded only when it is a recognized place also stated by
// the posting's own location. Shift, specialty and grade suffixes remain identity.
// Normalization stays in Go rather than introducing a second SQL definition.
//
// A title that normalizes to nothing yields no key, per RoleKey's contract: every blank title
// would otherwise share one bucket and merge unrelated postings.
func bucketByRole(rows []db.FuzzyDedupCandidateTitlesForCompanyRow) (judged []int64, comparable map[string][]int64) {
	buckets := make(map[string][]int64)
	for _, row := range rows {
		// The company is fixed for the whole call, so it adds nothing to the key here.
		key := fuzzyRoleKey(row.Title, row.Location)
		if key == "" {
			judged = append(judged, row.ID)
			continue
		}
		buckets[key] = append(buckets[key], row.ID)
	}
	comparable = make(map[string][]int64, len(buckets))
	for key, ids := range buckets {
		if len(ids) > fuzzyMaxBucket {
			continue // not judged: skipped on cost, so its members keep whatever marker they hold
		}
		judged = append(judged, ids...)
		if len(ids) > 1 {
			comparable[key] = ids
		}
	}
	return judged, comparable
}

// clusterBucket assigns near-identical postings in one bucket to a canonical id, returning only
// the postings that MOVE — each mapped to its canon. The canon is the lowest id in its cluster, so
// the result is stable across runs and a re-run is a no-op.
//
// Membership is decided against the canon, never transitively. Similarity is not an equivalence
// relation: A can resemble B and B resemble C while A and C share almost nothing, and following
// that chain would walk a bucket into one blob. Comparing every candidate to the canon keeps a
// cluster as tight as its canon.
//
// Callers must only pass buckets keyed by a real company and title — the bucket is what stops this
// from merging unrelated roles, since two boilerplate-heavy postings of different jobs at one
// employer can share 0.98 of their vocabulary.
func clusterBucket(postings []fuzzyPosting, threshold float64) map[int64]int64 {
	if len(postings) < 2 {
		return map[int64]int64{}
	}
	ordered := make([]fuzzyPosting, len(postings))
	copy(ordered, postings)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })

	moved := make(map[int64]int64)
	claimed := make(map[int64]bool, len(ordered))
	for i, canon := range ordered {
		if claimed[canon.ID] {
			continue
		}
		for _, other := range ordered[i+1:] {
			if claimed[other.ID] {
				continue
			}
			if compatibleExperience(canon, other) && (jobhash.DescriptionSimilarity(canon.Signature, other.Signature) >= threshold || sameApplicationExcerpt(canon, other)) {
				claimed[other.ID] = true
				moved[other.ID] = canon.ID
			}
		}
	}
	return moved
}

var applicationEmail = regexp.MustCompile(`(?i)[a-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}`)

// A shortened social copy can lose enough paragraphs to fail Jaccard while
// retaining almost every word it publishes from the original. Require a shared
// application mailbox AND substantial near-contained text, inside the existing
// company/title bucket. An email alone never establishes vacancy identity.
func sameApplicationExcerpt(a, b fuzzyPosting) bool {
	if a.Title == "" || a.Title != b.Title {
		return false
	}
	small, large := a.Signature, b.Signature
	if len(small) > len(large) {
		small, large = large, small
	}
	if len(small) < 60 || jobhash.DescriptionSimilarity(small, large) < 0.65 {
		return false
	}
	shared := 0
	for word := range small {
		if _, ok := large[word]; ok {
			shared++
		}
	}
	if float64(shared)/float64(len(small)) < 0.97 {
		return false
	}
	for email := range b.Mailboxes {
		if a.Mailboxes[email] {
			return true
		}
	}
	return false
}

// Numeric requirements disappear from the word signatures. Keep an explicit
// conflict guard on BOTH matching paths, including high-Jaccard descriptions.
func compatibleExperience(a, b fuzzyPosting) bool {
	x, y := a.ExperienceMin, b.ExperienceMin
	return x == nil || y == nil || *x == *y
}

func newFuzzyPosting(id int64, title, description string) fuzzyPosting {
	mailboxes := map[string]bool{}
	for _, email := range applicationEmail.FindAllString(description, -1) {
		mailboxes[strings.ToLower(email)] = true
	}
	return fuzzyPosting{ID: id, Title: title, Signature: jobhash.DescriptionSignature(description), ExperienceMin: jobfacts.ExperienceYearsMin(description), Mailboxes: mailboxes}
}

func fuzzyRoleKey(title, rawLocation string) string {
	full := jobhash.FullRoleTitle(title)
	if full == "" {
		return ""
	}
	base := strings.TrimPrefix(jobhash.RoleKey("", title), "\x1e")
	if base == full {
		return full
	}
	if !strings.HasPrefix(full, base) {
		return full
	}
	suffix := strings.Trim(strings.TrimPrefix(full, base), " ,|@-–—")
	geo := location.Parse(suffix)
	if len(geo.Countries)+len(geo.Cities)+len(geo.Regions) == 0 {
		return full
	}
	words := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
	}
	if !strings.Contains(" "+words(rawLocation)+" ", " "+words(suffix)+" ") {
		return full
	}
	return base
}

package curriculum

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/strelov1/freehire/internal/platform/cache"
	"github.com/strelov1/freehire/internal/platform/db"
)

// PublicTrack deliberately contains no syllabus, matching evidence or reviewer data.
type PublicTrack struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int64  `json:"count"`
}
type PublicSummary struct {
	Tracks   []PublicTrack `json:"tracks"`
	Updating bool          `json:"updating"`
}

// PublicSummaryFor reports only current, public projections. Counts can lag writes
// by one minute; uncached result pages always recheck public visibility.
func PublicSummaryFor(ctx context.Context, q *db.Queries, c cache.Cache) (PublicSummary, error) {
	version, err := q.GetPublicCurriculumVersion(ctx)
	if err != nil {
		return PublicSummary{}, err
	}
	key := fmt.Sprintf("curriculum:public:%s:%d", MatcherVersion, version)
	if c != nil {
		if raw, ok, e := c.Get(ctx, key); e == nil && ok {
			var out PublicSummary
			if json.Unmarshal(raw, &out) == nil {
				return out, nil
			}
		}
	}
	rows, err := q.ListPublicCurriculumCounts(ctx, MatcherVersion)
	if err != nil {
		return PublicSummary{}, err
	}
	scan, err := q.GetCurriculumScan(ctx)
	if err != nil {
		return PublicSummary{}, err
	}
	out := PublicSummary{Tracks: make([]PublicTrack, 0, len(rows)), Updating: !scan.Complete}
	for _, r := range rows {
		out.Tracks = append(out.Tracks, PublicTrack{ID: r.ID, Label: r.Label, Count: r.Jobs})
	}
	if c != nil {
		if raw, e := json.Marshal(out); e == nil {
			_ = c.Set(ctx, key, raw, time.Minute)
		}
	}
	return out, nil
}

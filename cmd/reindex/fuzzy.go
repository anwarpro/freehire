package main

import (
	"context"

	"github.com/strelov1/freehire/internal/job/jobdedup"
	"github.com/strelov1/freehire/internal/platform/db"
)

type fuzzyCompanyQuerier interface {
	CompaniesWithFuzzyDedupCandidates(context.Context) ([]string, error)
	FuzzyDedupCandidateTitlesForCompany(context.Context, string) ([]db.FuzzyDedupCandidateTitlesForCompanyRow, error)
	GetJobDescriptionsByIDs(context.Context, []int64) ([]db.GetJobDescriptionsByIDsRow, error)
	MarkFuzzyDuplicatesForCompany(context.Context, db.MarkFuzzyDuplicatesForCompanyParams) (int64, error)
}

// collapseFuzzyDuplicates marks near-identical reposts the exact passes left split, one company at
// a time, and returns the rows re-marked. It runs LAST, over what the exact role-cluster and
// aggregator passes did not claim, so it only ever adds markers to leftovers and never contradicts
// a deterministic collapse.
//
// Descriptions are loaded only for buckets that survive the size filter — titles are cheap to ship,
// descriptions are not, and the largest bucket on prod holds 16 745 postings.
func collapseFuzzyDuplicates(ctx context.Context, q fuzzyCompanyQuerier) (int64, error) {
	companies, err := q.CompaniesWithFuzzyDedupCandidates(ctx)
	if err != nil {
		return 0, err
	}
	return forEachCompany(ctx, companies, func(ctx context.Context, company string) (int64, error) {
		return jobdedup.ReconcileCompany(ctx, q, company)
	})
}

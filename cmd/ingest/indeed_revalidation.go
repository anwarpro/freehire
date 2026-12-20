package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"github.com/strelov1/freehire/internal/platform/db"
	"strings"
)

func prepareIndeedRevalidation(ctx context.Context, pool *pgxpool.Pool) (sources.Source, error) {
	rows, err := db.New(pool).SelectIndeedRevalidationCandidates(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		id := sources.IndeedJobID(r.URL)
		if id != "" && r.ExternalID == ":"+id {
			ids = append(ids, strings.TrimPrefix(r.ExternalID, ":"))
		}
	}
	return sources.NewIndeedWithRevalidation(ids), nil
}

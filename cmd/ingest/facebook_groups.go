package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/pipeline"
	"github.com/strelov1/freehire/internal/ingest/sources"
	"log"
)

type facebookGroupAdapter struct{ jobs []sources.Job }

func (*facebookGroupAdapter) Provider() string { return "facebook" }
func (a *facebookGroupAdapter) Fetch(context.Context, sources.CompanyEntry) ([]sources.Job, error) {
	return a.jobs, nil
}

// Retain the old command as a safe no-op for stale schedules and manual calls.
// Museboard push processing is independently handled by facebook_intake.go.
func collectFacebookGroups(context.Context, *pgxpool.Pool, pipeline.Store) int {
	log.Print("Facebook scraping is disabled; use Museboard external push intake")
	return 0
}

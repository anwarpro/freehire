package companycareer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/strelov1/freehire/internal/dict/normalize"
	"github.com/strelov1/freehire/internal/ingest/boardcatalog"
	"github.com/strelov1/freehire/internal/platform/db"
)

// RunDiscovery drains a bounded durable queue. Claims expire after a crash; every
// result is fenced by attempt number and candidate version before any activation.
func (s Candidates) RunDiscovery(ctx context.Context, discoverer *Discoverer, limit, workers int) error {
	if limit < 1 || limit > 500 || workers < 1 || workers > 4 {
		return fmt.Errorf("invalid discovery worker bounds")
	}
	if err := s.Queries.ExpireCompanyCareerDiscoveryLeases(ctx); err != nil {
		return err
	}
	slots := make(chan struct{}, limit)
	for range limit {
		slots <- struct{}{}
	}
	close(slots)
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range slots {
				if ctx.Err() != nil {
					errs <- ctx.Err()
					return
				}
				task, err := s.Queries.ClaimCompanyCareerDiscovery(ctx)
				if errors.Is(err, pgx.ErrNoRows) {
					return
				}
				if err != nil {
					errs <- err
					return
				}
				one, cancel := context.WithTimeout(ctx, 90*time.Second)
				err = s.discoverOne(one, discoverer, task)
				cancel()
				if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
					err = s.finishDiscovery(ctx, discoverer, task, DiscoveryEvidence{}, Preview{}, "fetch_timeout")
				}
				if err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	var result error
	for err := range errs {
		result = errors.Join(result, err)
	}
	return result
}

func (s Candidates) discoverOne(ctx context.Context, d *Discoverer, task db.CompanyCareerDiscovery) error {
	c, err := s.Queries.GetCompanySourceCandidate(ctx, task.CandidateID)
	if err != nil {
		return err
	}
	evidence := DiscoveryEvidence{Visited: []string{}, HiringURLs: []string{}, Checks: []string{}}
	var preview Preview
	reason := ""
	if !discoveryCandidateCurrent(c, task) {
		reason = "candidate_changed"
	} else {
		shared, err := s.Queries.ListCompanySourceSharedHosts(ctx, c.ID)
		if err != nil {
			return err
		}
		if len(shared) > 0 {
			reason = "shared_website_needs_identity_review"
		} else {
			inputs, err := s.Queries.GetCompanyDiscoveryInputs(ctx, c.ID)
			if err != nil {
				return err
			}
			evidence, preview, reason = d.Discover(ctx, c.DisplayName, inputs)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.finishDiscovery(ctx, d, task, evidence, preview, reason)
}

func discoveryCandidateCurrent(c db.CompanySourceCandidate, t db.CompanyCareerDiscovery) bool {
	return c.Version == t.CandidateVersion && c.Status != "ignored" && !c.BoardID.Valid && !c.LinkedinSourceID.Valid && !c.FacebookSourceID.Valid
}

func (s Candidates) finishDiscovery(ctx context.Context, d *Discoverer, task db.CompanyCareerDiscovery, e DiscoveryEvidence, p Preview, reason string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.Queries.WithTx(tx)
	c, err := q.LockCompanyDiscoveryCandidate(ctx, task.CandidateID)
	if err != nil {
		return err
	}
	state := "needs_review"
	var boardID pgtype.Int8
	if !discoveryCandidateCurrent(c, task) {
		reason = "candidate_changed"
		state = "stale"
	}
	if reason == "" && e.Input != nil {
		slug := normalize.CompanySlug(c.DisplayName)
		if err = q.LockCompanyDiscoverySlug(ctx, slug); err != nil {
			return err
		}
		exists, err := q.CompanyDiscoverySlugExists(ctx, slug)
		if err != nil {
			return err
		}
		registry, err := q.ListCompanySourceRegistry(ctx)
		if err != nil {
			return err
		}
		for _, r := range registry {
			if r.Kind == "board" && (r.State == "active" || r.State == "pending") && r.Provider == p.Entry.Provider && r.Board == p.Entry.Board && r.Region == p.Entry.Region {
				exists = true
			}

			if r.State != "retired" && normalize.CompanySlug(r.Name) == slug {
				exists = true
			}
		}
		if exists {
			reason = "existing_company_group_needs_review"
		} else if !task.Automatic {
			reason = "verified_ready_for_review"
		} else {
			entry := p.Entry
			b, err := boardcatalog.NewInserter(boardcatalog.NewQueriesRepository(q), d.Service.Registry).Insert(ctx, boardcatalog.InsertInput{Company: c.DisplayName, URL: e.Input.URL, Provider: entry.Provider, Board: entry.Board, Region: entry.Region, CareerPage: entry.CareerPage, Surface: "company-career"}, boardcatalog.StatusPending)
			// A duplicate can abort the PostgreSQL transaction; keep activation and the
			// review event atomic and let the lease retry rather than writing partial state.
			if err != nil {
				return err
			}
			boardID = pgtype.Int8{Int64: b.ID, Valid: true}
			row, err := q.ReviewCompanySourceCandidate(ctx, db.ReviewCompanySourceCandidateParams{ID: c.ID, ExpectedVersion: c.Version, DisplayName: c.DisplayName, Status: "reviewed", Notes: c.Notes, ActorID: task.RequestedBy, BoardID: boardID})
			if err != nil {
				return err
			}
			snapshot, err := json.Marshal(map[string]any{"action": "automatic_career_onboarding", "candidate": row, "evidence": e})
			if err != nil {
				return err
			}
			if err = q.CreateCompanySourceReviewEvent(ctx, db.CreateCompanySourceReviewEventParams{CandidateID: c.ID, ActorID: task.RequestedBy, Version: row.Version, Snapshot: snapshot}); err != nil {
				return err
			}
			state = "enabled"
			reason = "verified_and_enabled"
		}
	}
	if reason == "website_unreachable" || reason == "fetch_timeout" {
		state = "failed"
		if task.Attempts < 3 {
			state = "queued"
		}
	}
	if reason == "" {
		reason = "no_supported_hiring_feed"
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	n, err := q.FinishCompanyCareerDiscovery(ctx, db.FinishCompanyCareerDiscoveryParams{CandidateID: task.CandidateID, Attempts: task.Attempts, State: state, Reason: reason, Evidence: payload, BoardID: boardID})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCandidateConflict
	}
	return tx.Commit(ctx)
}

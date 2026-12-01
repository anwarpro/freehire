package teamreview

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgerr"
)

type LinkedInSourceInput struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type LinkedInSourceUpdate struct {
	Name            string `json:"name"`
	Enabled         bool   `json:"enabled"`
	ExpectedVersion int64  `json:"expected_version"`
}

func (s *Service) LinkedInSources(ctx context.Context, actor int64) ([]db.LinkedinFeedSource, error) {
	a, err := s.Access(ctx, actor)
	if err != nil {
		return nil, err
	}
	if err = require(a, true); err != nil {
		return nil, err
	}
	return s.q.ListLinkedInFeedSources(ctx)
}
func (s *Service) CreateLinkedInSource(ctx context.Context, actor int64, in LinkedInSourceInput) (db.LinkedinFeedSource, error) {
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return db.LinkedinFeedSource{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return db.LinkedinFeedSource{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err = validateName(in.Name); err != nil {
		return db.LinkedinFeedSource{}, err
	}
	normalized, err := linkedinfeed.NormalizeURL(in.URL)
	if err != nil {
		return db.LinkedinFeedSource{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	rows, err := q.ListLinkedInFeedSources(ctx)
	if err != nil {
		return db.LinkedinFeedSource{}, err
	}
	if len(rows) >= 100 {
		return db.LinkedinFeedSource{}, fmt.Errorf("%w: maximum 100 LinkedIn sources", ErrInvalid)
	}
	row, err := q.CreateLinkedInFeedSource(ctx, db.CreateLinkedInFeedSourceParams{Name: in.Name, URL: normalized})
	if pgerr.IsUniqueViolation(err) {
		return row, fmt.Errorf("%w: this LinkedIn page is already saved", ErrConflict)
	}
	if err != nil {
		return row, err
	}
	return row, tx.Commit(ctx)
}
func (s *Service) UpdateLinkedInSource(ctx context.Context, actor, id int64, in LinkedInSourceUpdate) (db.LinkedinFeedSource, error) {
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return db.LinkedinFeedSource{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return db.LinkedinFeedSource{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err = validateName(in.Name); err != nil {
		return db.LinkedinFeedSource{}, err
	}
	row, err := q.UpdateLinkedInFeedSource(ctx, db.UpdateLinkedInFeedSourceParams{ID: id, Name: in.Name, Enabled: in.Enabled, Version: in.ExpectedVersion})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrConflict
	}
	if err != nil {
		return row, err
	}
	return row, tx.Commit(ctx)
}

package teamreview

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgerr"
)

type FacebookSourceInput struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type FacebookSourceUpdate struct {
	Name            string `json:"name"`
	Enabled         bool   `json:"enabled"`
	ExpectedVersion int64  `json:"expected_version"`
}

func (s *Service) FacebookSources(ctx context.Context, actor int64) ([]db.FacebookGroupSource, error) {
	a, err := s.Access(ctx, actor)
	if err != nil {
		return nil, err
	}
	if err = require(a, true); err != nil {
		return nil, err
	}
	return s.q.ListFacebookGroupSources(ctx)
}
func (s *Service) CreateFacebookSource(ctx context.Context, actor int64, in FacebookSourceInput) (db.FacebookGroupSource, error) {
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return db.FacebookGroupSource{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return db.FacebookGroupSource{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err = validateName(in.Name); err != nil {
		return db.FacebookGroupSource{}, err
	}
	normalized, err := facebookfeed.NormalizeURL(in.URL)
	if err != nil {
		return db.FacebookGroupSource{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	rows, err := q.ListFacebookGroupSources(ctx)
	if err != nil {
		return db.FacebookGroupSource{}, err
	}
	if len(rows) >= 100 {
		return db.FacebookGroupSource{}, fmt.Errorf("%w: maximum 100 Facebook groups", ErrInvalid)
	}
	row, err := q.CreateFacebookGroupSource(ctx, db.CreateFacebookGroupSourceParams{Name: in.Name, URL: normalized})
	if pgerr.IsUniqueViolation(err) {
		return row, fmt.Errorf("%w: this Facebook group is already saved", ErrConflict)
	}
	if err != nil {
		return row, err
	}
	return row, tx.Commit(ctx)
}
func (s *Service) UpdateFacebookSource(ctx context.Context, actor, id int64, in FacebookSourceUpdate) (db.FacebookGroupSource, error) {
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return db.FacebookGroupSource{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return db.FacebookGroupSource{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if err = validateName(in.Name); err != nil {
		return db.FacebookGroupSource{}, err
	}
	row, err := q.UpdateFacebookGroupSource(ctx, db.UpdateFacebookGroupSourceParams{ID: id, Name: in.Name, Enabled: in.Enabled, Version: in.ExpectedVersion})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrConflict
	}
	if err != nil {
		return row, err
	}
	return row, tx.Commit(ctx)
}

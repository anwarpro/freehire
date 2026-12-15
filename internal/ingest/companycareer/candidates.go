package companycareer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/dict/normalize"
	"github.com/strelov1/freehire/internal/platform/db"
)

var (
	ErrCandidateInput    = errors.New("invalid company candidate input")
	ErrCandidateConflict = errors.New("company candidate changed; reload before saving")
)

// Candidates stages company lists and persists human reviews. Discovery is an
// explicitly requested, separate queue; importing or reviewing alone never fetches.
type Candidates struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
}

func (s Candidates) PreviewImport(ctx context.Context, in CandidateImportInput) (CandidateImportPreview, error) {
	p, err := parseCandidateCSV(in)
	if err != nil {
		return p.CandidateImportPreview, fmt.Errorf("%w: %s", ErrCandidateInput, err)
	}
	return candidateImportCounts(ctx, s.Queries, p)
}

func candidateImportCounts(ctx context.Context, q *db.Queries, p parsedCandidateImport) (CandidateImportPreview, error) {
	out := p.CandidateImportPreview
	row, err := q.GetCompanySourceImportByHash(ctx, p.Hash)
	if err == nil {
		out.AlreadyImported = true
		out.ImportID = row.ID
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out.ExistingGroups, err = q.CountExistingCompanyCandidates(ctx, p.Keys)
	out.NewGroups = int64(out.Groups) - out.ExistingGroups
	return out, err
}

func (s Candidates) Import(ctx context.Context, actor int64, in CandidateImportInput) (CandidateImportPreview, error) {
	p, err := parseCandidateCSV(in)
	if err != nil {
		return p.CandidateImportPreview, fmt.Errorf("%w: %s", ErrCandidateInput, err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return p.CandidateImportPreview, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.Queries.WithTx(tx)
	if err = q.LockCompanySourceImport(ctx); err != nil {
		return p.CandidateImportPreview, err
	}
	out, err := candidateImportCounts(ctx, q, p)
	if err != nil || out.AlreadyImported {
		return out, err
	}
	batch, err := q.CreateCompanySourceImport(ctx, db.CreateCompanySourceImportParams{ContentHash: p.Hash, Filename: p.Filename, Format: p.Format, RowCount: int64(p.Rows), ImportedBy: pgtype.Int8{Int64: actor, Valid: true}})
	if err != nil {
		return out, err
	}
	payload, err := json.Marshal(p.Records)
	if err != nil {
		return out, err
	}
	if err = q.ImportCompanySourceCandidates(ctx, payload); err != nil {
		return out, err
	}
	if err = q.ImportCompanySourceRows(ctx, db.ImportCompanySourceRowsParams{ImportID: batch.ID, Payload: payload}); err != nil {
		return out, err
	}
	if err = q.RecordCompanySourceImportEvents(ctx, db.RecordCompanySourceImportEventsParams{ActorID: actor, ImportID: batch.ID}); err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.ImportID = batch.ID
	return out, nil
}

type CandidateReviewInput struct {
	DisplayName     string `json:"display_name"`
	Status          string `json:"status"`
	Notes           string `json:"notes"`
	ExpectedVersion int64  `json:"expected_version"`
	SourceKind      string `json:"source_kind"`
	SourceID        int64  `json:"source_id"`
}

func CandidateStatusValid(status string) bool {
	return status == "imported" || status == "needs_research" || status == "reviewed" || status == "ignored"
}

func (s Candidates) Review(ctx context.Context, actor, id int64, in CandidateReviewInput) (db.CompanySourceCandidate, error) {
	var empty db.CompanySourceCandidate
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if candidateNameKey(in.DisplayName) == "" || utf8.RuneCountInString(in.DisplayName) > 200 || strings.ContainsFunc(in.DisplayName, unicode.IsControl) || !CandidateStatusValid(in.Status) || len(in.Notes) > 8000 || !utf8.ValidString(in.Notes) || strings.ContainsRune(in.Notes, '\x00') || in.ExpectedVersion < 1 {
		return empty, fmt.Errorf("%w: check company name, status, notes and version", ErrCandidateInput)
	}
	params := db.ReviewCompanySourceCandidateParams{ID: id, ExpectedVersion: in.ExpectedVersion, DisplayName: in.DisplayName, Status: in.Status, Notes: in.Notes, ActorID: pgtype.Int8{Int64: actor, Valid: true}}
	if in.SourceKind == "" {
		if in.SourceID != 0 {
			return empty, fmt.Errorf("%w: choose a source kind", ErrCandidateInput)
		}
	} else {
		if in.SourceID <= 0 {
			return empty, fmt.Errorf("%w: choose an existing source", ErrCandidateInput)
		}
		source := pgtype.Int8{Int64: in.SourceID, Valid: true}
		switch in.SourceKind {
		case "board":
			params.BoardID = source
		case "linkedin":
			params.LinkedinSourceID = source
		case "facebook_group":
			params.FacebookSourceID = source
		default:
			return empty, fmt.Errorf("%w: unsupported source kind", ErrCandidateInput)
		}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.Queries.WithTx(tx)
	row, err := q.ReviewCompanySourceCandidate(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, getErr := q.GetCompanySourceCandidate(ctx, id); errors.Is(getErr, pgx.ErrNoRows) {
			return empty, getErr
		} else if getErr != nil {
			return empty, getErr
		}
		return empty, ErrCandidateConflict
	}
	if err != nil {
		return empty, err
	}
	snapshot, err := json.Marshal(row)
	if err != nil {
		return empty, err
	}
	if err = q.CreateCompanySourceReviewEvent(ctx, db.CreateCompanySourceReviewEventParams{CandidateID: id, ActorID: params.ActorID, Version: row.Version, Snapshot: snapshot}); err != nil {
		return empty, err
	}
	if err = tx.Commit(ctx); err != nil {
		return empty, err
	}
	return row, nil
}

// Suggestions use the catalogue's company normalizer. They never merge identities
// or change source configuration; a reviewer must confirm the reference.
func (s Candidates) SourceSuggestions(ctx context.Context, candidate db.CompanySourceCandidate) ([]db.ListCompanySourceRegistryRow, error) {
	rows, err := s.Queries.ListCompanySourceRegistry(ctx)
	if err != nil {
		return nil, err
	}
	out := []db.ListCompanySourceRegistryRow{}
	key := normalize.CompanySlug(candidate.DisplayName)
	for _, row := range rows {
		selected := row.Kind == "board" && candidate.BoardID.Valid && row.ID == candidate.BoardID.Int64 || row.Kind == "linkedin" && candidate.LinkedinSourceID.Valid && row.ID == candidate.LinkedinSourceID.Int64 || row.Kind == "facebook_group" && candidate.FacebookSourceID.Valid && row.ID == candidate.FacebookSourceID.Int64
		if selected || key != "" && normalize.CompanySlug(row.Name) == key {
			out = append(out, row)
		}
	}
	return out, nil
}

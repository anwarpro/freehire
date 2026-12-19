package teamreview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/strelov1/freehire/internal/job/curriculum"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/pgconv"
)

type SyllabusInput struct {
	TrackID string `json:"track_id"`
	Label   string `json:"label"`
	Cohort  string `json:"cohort"`
	Source  string `json:"source"`
}
type SyllabusDetail struct {
	db.CurriculumSyllabus
	Analysis  curriculum.Analysis `json:"analysis"`
	Total     int                 `json:"total_sections"`
	Completed int                 `json:"completed_sections"`
}
type SyllabusPublishInput struct {
	ExpectedVersion int64               `json:"expected_version"`
	Analysis        curriculum.Analysis `json:"analysis"`
}

func syllabusDetail(row db.CurriculumSyllabus) (SyllabusDetail, error) {
	var chunks []string
	var parts []curriculum.Analysis
	if err := json.Unmarshal(row.Chunks, &chunks); err != nil {
		return SyllabusDetail{}, err
	}
	if err := json.Unmarshal(row.Results, &parts); err != nil {
		return SyllabusDetail{}, err
	}
	out := SyllabusDetail{CurriculumSyllabus: row, Analysis: curriculum.MergeSections(parts), Total: len(chunks), Completed: len(parts)}
	// Source and structured analysis are sufficient for review; don't duplicate all
	// internal chunk/result payloads in every browser response.
	out.Chunks = nil
	out.Results = nil
	return out, nil
}
func (s *Service) RequireCurriculumAdmin(ctx context.Context, actor int64) error {
	a, err := s.Access(ctx, actor)
	if err != nil {
		return err
	}
	return require(a, true)
}
func (s *Service) Syllabuses(ctx context.Context, actor int64) ([]db.ListCurriculumSyllabusesRow, error) {
	if err := s.RequireCurriculumAdmin(ctx, actor); err != nil {
		return nil, err
	}
	return s.q.ListCurriculumSyllabuses(ctx)
}
func (s *Service) Syllabus(ctx context.Context, actor, id int64) (SyllabusDetail, error) {
	if err := s.RequireCurriculumAdmin(ctx, actor); err != nil {
		return SyllabusDetail{}, err
	}
	row, err := s.q.GetCurriculumSyllabus(ctx, id)
	if err != nil {
		return SyllabusDetail{}, err
	}
	return syllabusDetail(row)
}
func (s *Service) CreateSyllabus(ctx context.Context, actor int64, in SyllabusInput, model string) (SyllabusDetail, error) {
	in.TrackID = strings.TrimSpace(in.TrackID)
	in.Label = strings.TrimSpace(in.Label)
	in.Cohort = strings.TrimSpace(in.Cohort)
	// Reuse track validation without requiring the analysis to have run already.
	if _, err := curriculum.New(curriculum.Config{Tracks: []curriculum.Track{{ID: in.TrackID, Label: in.Label, Enabled: true, Minimum: 1, Skills: []curriculum.Skill{{Name: "Pending analysis", Aliases: []string{"pending-analysis"}}}}}}); err != nil {
		return SyllabusDetail{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if utf8.RuneCountInString(in.Cohort) > 120 || strings.ContainsFunc(in.Cohort, unicode.IsControl) {
		return SyllabusDetail{}, ErrInvalid
	}
	_, chunks, err := curriculum.NormalizeSyllabus(in.Source)
	if err != nil {
		return SyllabusDetail{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return SyllabusDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return SyllabusDetail{}, err
	}
	cached, cacheErr := q.FindCurriculumSyllabus(ctx, db.FindCurriculumSyllabusParams{TrackID: in.TrackID, Cohort: in.Cohort, SourceHash: curriculum.SourceHash(in.Label, in.Source), AnalysisVersion: curriculum.AnalysisVersion, Model: model})
	if cacheErr == nil {
		return syllabusDetail(cached)
	}
	if !errors.Is(cacheErr, pgx.ErrNoRows) {
		return SyllabusDetail{}, cacheErr
	}
	count, err := q.CountRecentCurriculumSyllabuses(ctx, pgconv.Int8(&actor))
	if err != nil {
		return SyllabusDetail{}, err
	}
	if count >= 4 {
		return SyllabusDetail{}, fmt.Errorf("%w: daily curriculum draft limit reached (4); resume an existing draft", ErrInvalid)
	}
	raw, _ := json.Marshal(chunks)
	row, err := q.CreateCurriculumSyllabus(ctx, db.CreateCurriculumSyllabusParams{TrackID: in.TrackID, Label: in.Label, Cohort: in.Cohort, Source: in.Source, SourceHash: curriculum.SourceHash(in.Label, in.Source), AnalysisVersion: curriculum.AnalysisVersion, Model: model, Chunks: raw, CreatedBy: pgconv.Int8(&actor)})
	if err != nil {
		return SyllabusDetail{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return SyllabusDetail{}, err
	}
	return syllabusDetail(row)
}

// AnalyzeSyllabusSection is a resumable worker step. The admin UI drives steps
// automatically; a closed tab/redeploy loses at most the leased step, not progress.
// No transaction or user lock spans a model call.
func (s *Service) AnalyzeSyllabusSection(ctx context.Context, actor, id int64, client *llm.Client) (SyllabusDetail, error) {
	tx, q, a, err := s.write(ctx, actor)
	if err != nil {
		return SyllabusDetail{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = require(a, true); err != nil {
		return SyllabusDetail{}, err
	}
	old, err := q.GetCurriculumSyllabus(ctx, id)
	if err != nil {
		return SyllabusDetail{}, err
	}
	if client == nil || old.Model != client.ModelID() || old.AnalysisVersion != curriculum.AnalysisVersion {
		return SyllabusDetail{}, fmt.Errorf("%w: model changed or unavailable; create a new analysis draft", ErrInvalid)
	}
	if old.Status == "ready" {
		return syllabusDetail(old)
	}
	row, err := q.ClaimCurriculumSyllabus(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SyllabusDetail{}, fmt.Errorf("%w: analysis is busy or exhausted its 40 attempts", ErrConflict)
	}
	if err != nil {
		return SyllabusDetail{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return SyllabusDetail{}, err
	}
	var chunks []string
	var parts []curriculum.Analysis
	_ = json.Unmarshal(row.Chunks, &chunks)
	_ = json.Unmarshal(row.Results, &parts)
	result, err := curriculum.AnalyzeSection(ctx, client, chunks[len(parts)])
	if err != nil {
		// Use a fresh bounded context if the browser disconnected. Never persist model
		// output, provider URLs or credentials in a user-visible error message.
		failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.q.FailCurriculumSection(failCtx, db.FailCurriculumSectionParams{ID: id, Attempts: row.Attempts, Error: "Analysis failed. Retry this section; completed sections are preserved."})
		return SyllabusDetail{}, fmt.Errorf("curriculum section analysis: %w", err)
	}
	tx2, q2, a2, err := s.write(ctx, actor)
	if err != nil {
		return SyllabusDetail{}, err
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if err = require(a2, true); err != nil {
		return SyllabusDetail{}, err
	}
	raw, _ := json.Marshal([]curriculum.Analysis{result})
	updated, err := q2.CompleteCurriculumSection(ctx, db.CompleteCurriculumSectionParams{ID: id, Attempts: row.Attempts, Result: raw})
	if err != nil {
		return SyllabusDetail{}, err
	}
	if err = tx2.Commit(ctx); err != nil {
		return SyllabusDetail{}, err
	}
	return syllabusDetail(updated)
}
func (s *Service) PublishSyllabus(ctx context.Context, actor, id int64, in SyllabusPublishInput) (CurriculumSettings, error) {
	draft, err := s.Syllabus(ctx, actor, id)
	if err != nil {
		return CurriculumSettings{}, err
	}
	if draft.Status != "ready" || draft.Completed != draft.Total {
		return CurriculumSettings{}, fmt.Errorf("%w: finish every syllabus section before publishing", ErrInvalid)
	}
	text, _, err := curriculum.NormalizeSyllabus(draft.Source)
	if err != nil {
		return CurriculumSettings{}, err
	}
	if len(in.Analysis.Topics) == 0 {
		return CurriculumSettings{}, fmt.Errorf("%w: curriculum needs taught skills", ErrInvalid)
	}
	if err = curriculum.ValidateAnalysis(in.Analysis, text); err != nil {
		return CurriculumSettings{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	settings, err := s.CurriculumSettings(ctx, actor)
	if err != nil {
		return CurriculumSettings{}, err
	}
	if settings.Version != in.ExpectedVersion {
		return CurriculumSettings{}, ErrConflict
	}
	track := curriculum.Track{ID: draft.TrackID, Label: draft.Label, Enabled: true, Minimum: 1, Profile: &curriculum.Profile{SyllabusID: id, Cohort: draft.Cohort, Policy: "coverage-v1", Topics: in.Analysis.Topics}}
	// Preserve a small editable legacy rule summary without limiting the full profile.
	for _, t := range in.Analysis.Topics {
		if len(track.Skills) < 30 {
			track.Skills = append(track.Skills, curriculum.Skill{Name: t.Name, Aliases: t.Aliases})
		}
	}
	found := false
	for i, t := range settings.Config.Tracks {
		if t.ID == track.ID {
			track.Enabled = t.Enabled
			settings.Config.Tracks[i] = track
			found = true
			break
		}
	}
	if !found {
		settings.Config.Tracks = append(settings.Config.Tracks, track)
	}
	return s.saveCurriculumSettings(ctx, actor, CurriculumConfigInput{ExpectedVersion: in.ExpectedVersion, Config: settings.Config}, id)
}

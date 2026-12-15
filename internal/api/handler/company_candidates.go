package handler

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/ingest/companycareer"
	"github.com/strelov1/freehire/internal/platform/db"
)

type companyCandidateHandlers struct {
	queries *db.Queries
	service companycareer.Candidates
}

func newCompanyCandidateHandlers(pool *pgxpool.Pool, q *db.Queries) *companyCandidateHandlers {
	return &companyCandidateHandlers{q, companycareer.Candidates{Pool: pool, Queries: q}}
}

func (h *companyCandidateHandlers) register(api fiber.Router, mw middleware) {
	group := api.Group("/moderation/company-candidates", mw.key, mw.moderator)
	group.Get("/imports", h.Imports)
	group.Post("/imports/preview", h.Preview)
	group.Post("/imports", h.Import)
	group.Get("/references", h.References)
	group.Get("/", h.List)
	group.Get("/discovery", h.Discovery)
	group.Post("/discovery", h.QueueDiscovery)
	group.Post("/discovery/:candidate/retry", h.RetryDiscovery)
	group.Get("/:id", h.Detail)
	group.Patch("/:id", h.Review)
}

func candidateError(err error) error {
	if errors.Is(err, companycareer.ErrCandidateInput) {
		return fiber.NewError(422, err.Error())
	}
	if errors.Is(err, companycareer.ErrCandidateConflict) {
		return fiber.NewError(409, err.Error())
	}
	return err
}

func candidateInput(c *fiber.Ctx) (companycareer.CandidateImportInput, error) {
	var in companycareer.CandidateImportInput
	if len(c.Body()) > 3*companycareer.MaxCandidateCSVBytes {
		return in, fiber.NewError(413, "CSV request is too large")
	}
	if err := c.BodyParser(&in); err != nil {
		return in, fiber.NewError(400, "Invalid CSV request")
	}
	return in, nil
}

func (h *companyCandidateHandlers) Preview(c *fiber.Ctx) error {
	in, err := candidateInput(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	out, err := h.service.PreviewImport(ctx, in)
	if err != nil {
		return candidateError(err)
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *companyCandidateHandlers) Import(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	in, err := candidateInput(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
	defer cancel()
	out, err := h.service.Import(ctx, actor, in)
	if err != nil {
		return candidateError(err)
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *companyCandidateHandlers) Imports(c *fiber.Ctx) error {
	rows, err := h.queries.ListCompanySourceImports(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": rows})
}

func candidateCursor(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, fiber.NewError(400, "Invalid pagination cursor")
	}
	return n, nil
}

func candidateID(c *fiber.Ctx) (int64, error) {
	n, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || n <= 0 {
		return 0, fiber.NewError(400, "Invalid company candidate")
	}
	return n, nil
}

func (h *companyCandidateHandlers) List(c *fiber.Ctx) error {
	after, err := candidateCursor(c.Query("after"))
	if err != nil {
		return err
	}
	status, search := c.Query("status"), strings.TrimSpace(c.Query("search"))
	if status != "" && !companycareer.CandidateStatusValid(status) || len(search) > 200 {
		return fiber.NewError(400, "Invalid candidate filter")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	rows, err := h.queries.ListCompanySourceCandidates(ctx, db.ListCompanySourceCandidatesParams{AfterID: after, Status: status, Search: search})
	if err != nil {
		return err
	}
	more := len(rows) > 50
	if more {
		rows = rows[:50]
	}
	var next int64
	if more {
		next = rows[len(rows)-1].ID
	}
	return c.JSON(fiber.Map{"data": rows, "meta": fiber.Map{"next_cursor": next}})
}

func (h *companyCandidateHandlers) Detail(c *fiber.Ctx) error {
	id, err := candidateID(c)
	if err != nil {
		return err
	}
	after, err := candidateCursor(c.Query("after"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	row, err := h.queries.GetCompanySourceCandidate(ctx, id)
	if err != nil {
		return err
	}
	inputs, err := h.queries.ListCompanySourceInputRows(ctx, db.ListCompanySourceInputRowsParams{CandidateID: id, AfterID: after})
	if err != nil {
		return err
	}
	more := len(inputs) > 100
	if more {
		inputs = inputs[:100]
	}
	var next int64
	if more {
		next = inputs[len(inputs)-1].ID
	}
	provenance := make([]fiber.Map, 0, len(inputs))
	for _, r := range inputs {
		provenance = append(provenance, fiber.Map{"id": r.ID, "import_id": r.ImportID, "row_number": r.RowNumber, "original_name": r.OriginalName, "district": r.District, "raw_fields": json.RawMessage(r.RawFields), "urls": r.Urls, "website_hosts": r.WebsiteHosts, "filename": r.Filename, "content_hash": r.ContentHash, "format": r.Format})
	}
	references, err := h.service.SourceSuggestions(ctx, row)
	if err != nil {
		return err
	}
	shared, err := h.queries.ListCompanySourceSharedHosts(ctx, id)
	if err != nil {
		return err
	}
	events, err := h.queries.ListCompanySourceReviewEvents(ctx, id)
	if err != nil {
		return err
	}
	history := make([]fiber.Map, 0, len(events))
	for _, e := range events {
		history = append(history, fiber.Map{"id": e.ID, "actor_id": e.ActorID, "version": e.Version, "snapshot": json.RawMessage(e.Snapshot), "created_at": e.CreatedAt})
	}
	return c.JSON(fiber.Map{"data": row, "rows": provenance, "references": references, "shared_candidates": shared, "events": history, "meta": fiber.Map{"next_cursor": next}})
}

func (h *companyCandidateHandlers) Review(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := candidateID(c)
	if err != nil {
		return err
	}
	if len(c.Body()) > 16384 {
		return fiber.NewError(413, "Review is too large")
	}
	var in companycareer.CandidateReviewInput
	if err = c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "Invalid company review")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	row, err := h.service.Review(ctx, actor, id, in)
	if err != nil {
		return candidateError(err)
	}
	return c.JSON(fiber.Map{"data": row})
}

func (h *companyCandidateHandlers) References(c *fiber.Ctx) error {
	search := strings.TrimSpace(c.Query("search"))
	if len(search) < 2 || len(search) > 200 {
		return fiber.NewError(400, "Enter 2–200 characters to search existing sources")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	rows, err := h.queries.ListCompanySourceRegistry(ctx)
	if err != nil {
		return err
	}
	out := []db.ListCompanySourceRegistryRow{}
	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.Name+" "+row.URL), strings.ToLower(search)) {
			out = append(out, row)
			if len(out) == 30 {
				break
			}
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

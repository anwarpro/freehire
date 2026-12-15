package handler

import (
	"context"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/strelov1/freehire/internal/platform/db"
)

type companyDiscoveryInput struct {
	CandidateIDs []int64 `json:"candidate_ids"`
	Automatic    bool    `json:"automatic"`
	Limit        int32   `json:"limit"`
}

func discoveryInput(c *fiber.Ctx) (companyDiscoveryInput, error) {
	in := companyDiscoveryInput{Limit: 5000, CandidateIDs: []int64{}}
	if len(c.Body()) > 100000 {
		return in, fiber.NewError(413, "Discovery request is too large")
	}
	if err := c.BodyParser(&in); err != nil {
		return in, fiber.NewError(400, "Invalid discovery request")
	}
	if in.Limit < 1 || in.Limit > 5000 || len(in.CandidateIDs) > 5000 {
		return in, fiber.NewError(422, "Choose up to 5,000 candidates")
	}
	for _, id := range in.CandidateIDs {
		if id <= 0 {
			return in, fiber.NewError(422, "Invalid candidate id")
		}
	}
	if in.CandidateIDs == nil {
		in.CandidateIDs = []int64{}
	}
	return in, nil
}

func (h *companyCandidateHandlers) QueueDiscovery(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	in, err := discoveryInput(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	ids, err := h.queries.EnqueueCompanyCareerDiscovery(ctx, db.EnqueueCompanyCareerDiscoveryParams{ActorID: pgtype.Int8{Int64: actor, Valid: true}, Automatic: in.Automatic, CandidateIds: in.CandidateIDs, BatchLimit: in.Limit})
	if err != nil {
		return err
	}
	return c.Status(202).JSON(fiber.Map{"data": fiber.Map{"queued": len(ids), "automatic": in.Automatic}})
}

func (h *companyCandidateHandlers) RetryDiscovery(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(c.Params("candidate"), 10, 64)
	if err != nil || id <= 0 {
		return fiber.NewError(400, "Invalid candidate id")
	}
	in, err := discoveryInput(c)
	if err != nil {
		return err
	}
	n, err := h.queries.ResetCompanyCareerDiscovery(c.Context(), db.ResetCompanyCareerDiscoveryParams{ActorID: pgtype.Int8{Int64: actor, Valid: true}, Automatic: in.Automatic, CandidateID: id})
	if err != nil {
		return err
	}
	if n != 1 {
		return fiber.NewError(409, "Only unresolved, unlinked candidates can be retried")
	}
	return c.Status(202).JSON(fiber.Map{"data": fiber.Map{"queued": n, "automatic": in.Automatic}})
}

func (h *companyCandidateHandlers) Discovery(c *fiber.Ctx) error {
	after, err := candidateCursor(c.Query("after"))
	if err != nil {
		return err
	}
	state := c.Query("state")
	switch state {
	case "", "queued", "running", "enabled", "needs_review", "failed", "stale":
	default:
		return fiber.NewError(400, "Invalid discovery state")
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	rows, err := h.queries.ListCompanyCareerDiscoveries(ctx, db.ListCompanyCareerDiscoveriesParams{AfterID: after, State: state})
	if err != nil {
		return err
	}
	var next int64
	if len(rows) > 50 {
		rows = rows[:50]
		next = rows[len(rows)-1].CandidateID
	}
	counts, err := h.queries.CountCompanyCareerDiscoveryStates(ctx)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": rows, "counts": counts, "meta": fiber.Map{"next_cursor": next}})
}

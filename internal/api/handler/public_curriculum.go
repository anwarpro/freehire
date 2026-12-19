package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/job/curriculum"
	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/cache"
	"github.com/strelov1/freehire/internal/platform/db"
)

type publicCurriculumHandlers struct {
	queries *db.Queries
	cache   cache.Cache
}

func (h *publicCurriculumHandlers) register(api fiber.Router, mw middleware) {
	readLimit := publicReadLimiter(mw.public)
	api.Get("/curriculum/tracks", readLimit, h.summary)
	api.Get("/curriculum/tracks/:track/jobs", readLimit, h.jobs)
}
func (h *publicCurriculumHandlers) summary(c *fiber.Ctx) error {
	if h.queries == nil {
		return fiber.ErrServiceUnavailable
	}
	out, err := curriculum.PublicSummaryFor(c.Context(), h.queries, h.cache)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": out})
}
func (h *publicCurriculumHandlers) jobs(c *fiber.Ctx) error {
	if h.queries == nil {
		return fiber.ErrServiceUnavailable
	}
	limit, offset, err := pageParams(c)
	if err != nil {
		return err
	}
	track, err := h.queries.GetPublicCurriculumTrack(c.Context(), c.Params("track"))
	if err != nil {
		return err
	}
	rows, err := h.queries.ListPublicCurriculumJobs(c.Context(), db.ListPublicCurriculumJobsParams{MatcherVersion: curriculum.MatcherVersion, Track: track.ID, PageLimit: int32(limit), PageOffset: int32(offset)})
	if err != nil {
		return err
	}
	var total int64
	if len(rows) > 0 {
		total = rows[0].Total
	} else {
		// An empty page carries no window-count row. Keep the exact total for
		// empty tracks and offsets past the end without fetching any job bodies.
		total, err = h.queries.CountPublicCurriculumJobs(c.Context(), db.CountPublicCurriculumJobsParams{MatcherVersion: curriculum.MatcherVersion, Track: track.ID})
		if err != nil {
			return err
		}
	}
	jobs := make([]db.Job, len(rows))
	for i, row := range rows {
		jobs[i] = row.Job
	}
	views, err := jobview.FromRows(jobs)
	if err != nil {
		return err
	}
	return listResponse(c, views, total, limit, offset)
}

package handler

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/ai/plan"
	"github.com/strelov1/freehire/internal/api/ratelimit"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
	"github.com/strelov1/freehire/internal/job/curriculum"
	"github.com/strelov1/freehire/internal/platform/llm"
)

func (h *teamReviewHandlers) registerSyllabuses(group fiber.Router, mw middleware) {
	admin := func(c *fiber.Ctx) error {
		actor, err := requireUserID(c)
		if err != nil {
			return err
		}
		if err = h.service.RequireCurriculumAdmin(c.UserContext(), actor); err != nil {
			return teamError(err)
		}
		return c.Next()
	}
	group.Get("/curriculum/syllabuses", admin, h.syllabuses)
	group.Get("/curriculum/syllabuses/:id", admin, h.syllabus)
	group.Post("/curriculum/syllabuses", admin, h.createSyllabus)
	// Existing tests mount team routes without the model middleware. Fail closed
	// there and on any unconfigured deployment rather than silently skipping it.
	paid := mw.paidAI
	if paid == nil {
		paid = func(_ plan.Feature) fiber.Handler {
			return func(c *fiber.Ctx) error { return fiber.NewError(503, "Curriculum AI is unavailable") }
		}
	}
	group.Post("/curriculum/syllabuses/:id/analyze", admin, paid(unmeteredAI), ratelimit.Middleware(mw.throttler, ratelimit.KeyByUserOrIP("curriculum-analysis"), 20, time.Minute), h.analyzeSyllabus)
	group.Post("/curriculum/syllabuses/:id/publish", admin, h.publishSyllabus)
}
func syllabusID(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.NewError(400, "Invalid curriculum draft")
	}
	return id, nil
}
func (h *teamReviewHandlers) syllabuses(c *fiber.Ctx) error {
	actor, _ := requireUserID(c)
	out, err := h.service.Syllabuses(c.UserContext(), actor)
	if err != nil {
		return teamError(err)
	}
	return c.JSON(fiber.Map{"data": out})
}
func (h *teamReviewHandlers) syllabus(c *fiber.Ctx) error {
	actor, _ := requireUserID(c)
	id, err := syllabusID(c)
	if err != nil {
		return err
	}
	out, err := h.service.Syllabus(c.UserContext(), actor, id)
	if err != nil {
		return teamError(err)
	}
	if c.Query("include_source") != "true" {
		out.Source = ""
	}
	return c.JSON(fiber.Map{"data": out})
}
func (h *teamReviewHandlers) createSyllabus(c *fiber.Ctx) error {
	if h.syllabusLLM.client == nil {
		return fiber.NewError(503, "Curriculum AI is unavailable")
	}
	if len(c.Body()) > curriculum.MaxSourceBytes+65536 {
		return fiber.NewError(413, "Curriculum request exceeds 3 MiB")
	}
	var in teamreview.SyllabusInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "Invalid curriculum draft")
	}
	actor, _ := requireUserID(c)
	out, err := h.service.CreateSyllabus(c.UserContext(), actor, in, h.syllabusLLM.client.ModelID())
	if err != nil {
		return teamError(err)
	}
	out.Source = ""
	return c.Status(201).JSON(fiber.Map{"data": out})
}
func (h *teamReviewHandlers) analyzeSyllabus(c *fiber.Ctx) error {
	actor, _ := requireUserID(c)
	id, err := syllabusID(c)
	if err != nil {
		return err
	}
	client, err := h.syllabusLLM.bind(c.UserContext(), actor, llm.Feature("curriculum-analysis"))
	if err != nil {
		return err
	}

	out, err := h.service.Syllabus(c.UserContext(), actor, id)
	if err != nil {
		return teamError(err)
	}
	if out.Status == "ready" {
		return c.JSON(fiber.Map{"data": out})
	}
	if _, loaded := h.syllabusJobs.LoadOrStore(id, true); !loaded {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.UserContext()), 35*time.Minute)
		go func() {
			defer cancel()
			defer h.syllabusJobs.Delete(id)
			for section := 0; section < curriculum.MaxChunks; section++ {
				result, runErr := h.service.AnalyzeSyllabusSection(ctx, actor, id, client)
				if runErr != nil {
					log.Printf("curriculum analysis draft=%d: %v", id, runErr)
					return
				}
				if result.Status == "ready" {
					return
				}
			}
		}()
	}
	out.Source = ""
	return c.Status(202).JSON(fiber.Map{"data": out})
}
func (h *teamReviewHandlers) publishSyllabus(c *fiber.Ctx) error {
	actor, _ := requireUserID(c)
	id, err := syllabusID(c)
	if err != nil {
		return err
	}
	if len(c.Body()) > 2*1024*1024 {
		return fiber.NewError(413, "Curriculum analysis is too large")
	}
	var in teamreview.SyllabusPublishInput
	if err = c.BodyParser(&in); err != nil {
		return fiber.NewError(400, "Invalid curriculum publication")
	}
	out, err := h.service.PublishSyllabus(c.UserContext(), actor, id, in)
	if err != nil {
		return teamError(err)
	}
	return c.JSON(fiber.Map{"data": out})
}

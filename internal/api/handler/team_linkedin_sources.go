package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/ingest/linkedinfeed"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
)

func (h *teamReviewHandlers) linkedInSources(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	rows, err := h.service.LinkedInSources(c.Context(), actor)
	if err != nil {
		return teamError(err)
	}
	config, configErr := linkedinfeed.LoadConfig()
	if configErr != nil {
		config.Settings.Configured = false
		config.Settings.Message = configErr.Error()
	}
	return c.JSON(fiber.Map{"data": rows, "meta": config.Settings})
}
func (h *teamReviewHandlers) createLinkedInSource(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in teamreview.LinkedInSourceInput
	if err = teamBody(c, &in); err != nil {
		return err
	}
	row, err := h.service.CreateLinkedInSource(c.Context(), actor, in)
	if err != nil {
		return teamError(err)
	}
	return c.Status(201).JSON(fiber.Map{"data": row})
}
func (h *teamReviewHandlers) updateLinkedInSource(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := teamMemberID(c)
	if err != nil {
		return err
	}
	var in teamreview.LinkedInSourceUpdate
	if err = teamBody(c, &in); err != nil {
		return err
	}
	row, err := h.service.UpdateLinkedInSource(c.Context(), actor, id, in)
	if err != nil {
		return teamError(err)
	}
	return c.JSON(fiber.Map{"data": row})
}

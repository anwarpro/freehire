package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
)

func (h *teamReviewHandlers) facebookSources(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	rows, err := h.service.FacebookSources(c.Context(), actor)
	if err != nil {
		return teamError(err)
	}
	config, configErr := facebookfeed.LoadConfig()
	if configErr != nil {
		config.Settings.Configured = false
		config.Settings.Message = configErr.Error()
	}
	return c.JSON(fiber.Map{"data": rows, "meta": config.Settings})
}
func (h *teamReviewHandlers) createFacebookSource(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in teamreview.FacebookSourceInput
	if err = teamBody(c, &in); err != nil {
		return err
	}
	row, err := h.service.CreateFacebookSource(c.Context(), actor, in)
	if err != nil {
		return teamError(err)
	}
	return c.Status(201).JSON(fiber.Map{"data": row})
}
func (h *teamReviewHandlers) updateFacebookSource(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := teamMemberID(c)
	if err != nil {
		return err
	}
	var in teamreview.FacebookSourceUpdate
	if err = teamBody(c, &in); err != nil {
		return err
	}
	row, err := h.service.UpdateFacebookSource(c.Context(), actor, id, in)
	if err != nil {
		return teamError(err)
	}
	return c.JSON(fiber.Map{"data": row})
}

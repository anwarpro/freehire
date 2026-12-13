package handler

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/api/ratelimit"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/facebookfeed"
	"github.com/strelov1/freehire/internal/ingest/teamreview"
	"github.com/strelov1/freehire/internal/platform/db"
)

type socialKeyLocal struct{}

//go:embed social_intake.openapi.json
var socialIntakeOpenAPI []byte

type socialIntakeHandlers struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	team   *teamreview.Service
	intake facebookfeed.Intake
}

func newSocialIntakeHandlers(pool *pgxpool.Pool, q *db.Queries, team *teamreview.Service) *socialIntakeHandlers {
	return &socialIntakeHandlers{pool: pool, q: q, team: team, intake: facebookfeed.Intake{Pool: pool, Queries: q}}
}
func (h *socialIntakeHandlers) registerPublic(api fiber.Router, mw middleware) {
	api.Get("/integrations/social-posts/openapi.json", publicReadLimiter(mw.public), func(c *fiber.Ctx) error {
		c.Set("Content-Type", "application/json")
		return c.Send(socialIntakeOpenAPI)
	})
}
func (h *socialIntakeHandlers) register(api fiber.Router, mw middleware) {
	h.registerPublic(api, mw)
	group := api.Group("/integrations/social-posts", func(c *fiber.Ctx) error { c.Set("Cache-Control", "private, no-store"); return c.Next() },
		ratelimit.MiddlewareIgnoringTrustedPeers(mw.throttler, ratelimit.KeyByIP("social-intake-auth"), 120, time.Minute), h.authenticate)
	limit := ratelimit.MiddlewareIgnoringTrustedPeers(mw.throttler, func(c *fiber.Ctx) string {
		k := c.Locals(socialKeyLocal{}).(db.AuthenticateSocialIngestKeyRow)
		return "social-intake:" + strconv.FormatInt(k.ID, 10)
	}, 60, time.Minute)
	group.Get("/sources", limit, h.sources)
	group.Post("", limit, h.submit)
	group.Get("/batches/:id", limit, h.receipt)
	admin := api.Group("/team/social-intake-keys", mw.cookie, h.admin)
	admin.Get("", h.listKeys)
	admin.Post("", h.createKey)
	admin.Delete("/:id", h.revokeKey)
}
func (h *socialIntakeHandlers) admin(c *fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	id, err := requireUserID(c)
	if err != nil {
		return err
	}
	a, err := h.team.Access(c.Context(), id)
	if err != nil {
		return err
	}
	if a.Role != "admin" {
		return fiber.NewError(403, "Team admin access required")
	}
	return c.Next()
}
func (h *socialIntakeHandlers) authenticate(c *fiber.Ctx) error {
	if c.Get("Content-Encoding") != "" {
		return fiber.NewError(415, "Encoded requests are not accepted")
	}
	header := c.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer fhk_") || len(header) != 54 {
		return fiber.NewError(401, "Intake bearer key required")
	}
	key, err := h.q.AuthenticateSocialIngestKey(c.Context(), auth.HashAPIKey(strings.TrimPrefix(header, "Bearer ")))
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(401, "Invalid, revoked or expired intake key")
	}
	if err != nil {
		return err
	}
	c.Locals(socialKeyLocal{}, key)
	return c.Next()
}
func strictSocialBody(c *fiber.Ctx, out any) error {
	if c.Get("Content-Encoding") != "" {
		return fiber.NewError(415, "Encoded requests are not accepted")
	}
	if len(c.Body()) > 450000 {
		return fiber.NewError(413, "Intake request exceeds 450000 bytes")
	}
	if !strings.HasPrefix(strings.ToLower(c.Get("Content-Type")), "application/json") {
		return fiber.NewError(415, "Use application/json")
	}
	d := json.NewDecoder(bytes.NewReader(c.Body()))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return fiber.NewError(400, "Invalid JSON or unsupported field")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fiber.NewError(400, "Expected one JSON object")
	}
	return nil
}
func (h *socialIntakeHandlers) sources(c *fiber.Ctx) error {
	k := c.Locals(socialKeyLocal{}).(db.AuthenticateSocialIngestKeyRow)
	rows, err := h.q.SocialIngestSources(c.Context(), k.SourceIds)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": rows, "meta": fiber.Map{"schema_version": 1, "max_batch_posts": 20, "daily_limit": k.DailyLimit, "public_only": true}})
}
func (h *socialIntakeHandlers) submit(c *fiber.Ctx) error {
	var b facebookfeed.IntakeBatch
	if err := strictSocialBody(c, &b); err != nil {
		return err
	}
	k := c.Locals(socialKeyLocal{}).(db.AuthenticateSocialIngestKeyRow)
	r, err := h.intake.Submit(c.Context(), k.ID, b)
	if err != nil {
		switch {
		case errors.Is(err, facebookfeed.ErrIntakeInvalid):
			return fiber.NewError(400, err.Error())
		case errors.Is(err, facebookfeed.ErrIntakeForbidden):
			return fiber.NewError(403, err.Error())
		case errors.Is(err, facebookfeed.ErrIntakeConflict):
			return fiber.NewError(409, err.Error())
		case errors.Is(err, facebookfeed.ErrIntakeLimit):
			c.Set("Retry-After", "3600")
			return fiber.NewError(429, err.Error())
		case errors.Is(err, pgx.ErrNoRows):
			return fiber.NewError(401, "Intake key is no longer active")
		default:
			return err
		}
	}
	c.Set("Location", "/api/v1/integrations/social-posts/batches/"+r.ID)
	return c.Status(202).JSON(fiber.Map{"data": r})
}
func (h *socialIntakeHandlers) receipt(c *fiber.Ctx) error {
	k := c.Locals(socialKeyLocal{}).(db.AuthenticateSocialIngestKeyRow)
	r, err := h.intake.Receipt(c.Context(), k.ID, c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": r})
}
func (h *socialIntakeHandlers) listKeys(c *fiber.Ctx) error {
	rows, err := h.q.ListSocialIngestKeys(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": rows})
}
func (h *socialIntakeHandlers) createKey(c *fiber.Ctx) error {
	var in struct {
		Name            string  `json:"name"`
		SourceIDs       []int64 `json:"source_ids"`
		DailyLimit      int32   `json:"daily_limit"`
		PublicConfirmed bool    `json:"public_groups_confirmed"`
	}
	if err := strictSocialBody(c, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if !in.PublicConfirmed || len(in.Name) < 1 || len(in.Name) > 80 || len(in.SourceIDs) < 1 || len(in.SourceIDs) > 20 || in.DailyLimit < 1 || in.DailyLimit > 1000 {
		return fiber.NewError(400, "Confirm public groups, select 1-20 sources and a daily limit of 1-1000")
	}
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(c.Context()) }()
	q := h.q.WithTx(tx)
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	if _, err = q.LockTeamUsers(c.Context(), []int64{actor}); err != nil {
		return err
	}
	access, err := q.GetTeamAccess(c.Context(), actor)
	if err != nil {
		return err
	}
	if access.TeamRole != "admin" {
		return fiber.NewError(403, "Team admin access required")
	}
	rows, err := q.LockSocialIngestSources(c.Context(), in.SourceIDs)
	if err != nil {
		return err
	}
	if len(rows) != len(in.SourceIDs) {
		return fiber.NewError(400, "Unknown or repeated source")
	}
	for _, row := range rows {
		if !row.Enabled {
			return fiber.NewError(400, "Enable selected sources first")
		}
	}
	token, hash, prefix, err := auth.GenerateAPIKey()
	if err != nil {
		return err
	}
	k, err := q.CreateSocialIngestKey(c.Context(), db.CreateSocialIngestKeyParams{Name: in.Name, TokenHash: hash, TokenPrefix: prefix, SourceIds: in.SourceIDs, DailyLimit: int64(in.DailyLimit), CreatedBy: actor})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err = q.SetExternalFacebookSource(c.Context(), row.ID); err != nil {
			return err
		}
	}
	if err = tx.Commit(c.Context()); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"data": fiber.Map{"id": k.ID, "name": k.Name, "token": token, "source_ids": k.SourceIds, "expires_at": k.ExpiresAt, "daily_limit": k.DailyLimit}})
}
func (h *socialIntakeHandlers) revokeKey(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id < 1 {
		return fiber.NewError(400, "Invalid key ID")
	}
	_, err = h.q.RevokeSocialIngestKey(c.Context(), id)
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

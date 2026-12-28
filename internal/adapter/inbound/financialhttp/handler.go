package financialhttp

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
	"github.com/gofiber/fiber/v2"
)

type useCases interface {
	Create(context.Context, app.Actor, app.CreateInput) (app.CreateResult, error)
	Decide(context.Context, app.Actor, string, domain.Action, string) (domain.Decision, error)
	Execute(context.Context, app.Actor, string, string) (domain.Execution, error)
}

type Handler struct {
	useCases useCases
	actor    func(context.Context) app.Actor
}

func New(useCases useCases, actor func(context.Context) app.Actor) *Handler {
	return &Handler{useCases: useCases, actor: actor}
}

type createBody struct {
	AmountCents int64  `json:"amount_cents"`
	Beneficiary string `json:"beneficiary"`
	Description string `json:"description"`
}

type requestResponse struct {
	ID          string        `json:"id"`
	RequesterID string        `json:"requester_id"`
	Status      domain.Status `json:"status"`
	Currency    string        `json:"currency"`
	CreatedAt   time.Time     `json:"created_at"`
	createBody
}

func (h *Handler) Create(c *fiber.Ctx) error {
	ctx := c.UserContext()
	actor := h.actor(ctx)
	if err := actor.AuthorizeCreation(); err != nil {
		return authorizationError(c, err, "Requester profile required")
	}

	key := c.Get("Idempotency-Key")
	if key == "" || len(key) > 128 || strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == ',' }) >= 0 {
		return respondError(c, fiber.StatusBadRequest, "validation_error", "A valid Idempotency-Key header is required")
	}
	var body createBody
	if !c.Is("json") || c.BodyParser(&body) != nil {
		return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
	}
	result, err := h.useCases.Create(ctx, actor, app.CreateInput{Key: key, Details: domain.Details(body)})
	switch {
	case errors.Is(err, domain.ErrInvalidDetails):
		return respondError(c, fiber.StatusBadRequest, "validation_error", "Provide a positive amount in cents, a beneficiary up to 200 characters, and a description up to 1000 characters")
	case errors.Is(err, app.ErrIdempotencyConflict):
		return respondError(c, fiber.StatusConflict, "conflict", "Idempotency key already used for different request data")
	case err != nil:
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot create request")
	}
	if result.Created {
		c.Status(fiber.StatusCreated)
	}
	return c.JSON(newRequestResponse(result.Request))
}

func newRequestResponse(request domain.Request) requestResponse {
	return requestResponse{
		ID: request.ID, RequesterID: request.RequesterID, Status: request.Status, Currency: request.Currency,
		CreatedAt: request.CreatedAt, createBody: createBody(request.Details),
	}
}

type decisionResponse struct {
	RequestID  string        `json:"request_id"`
	ApproverID string        `json:"approver_id"`
	Action     domain.Action `json:"action"`
	Reason     string        `json:"reason,omitempty"`
	Status     domain.Status `json:"status"`
	CreatedAt  time.Time     `json:"created_at"`
}

func (h *Handler) Approve(c *fiber.Ctx) error { return h.decide(c, domain.Approve) }
func (h *Handler) Reject(c *fiber.Ctx) error  { return h.decide(c, domain.Reject) }

func (h *Handler) decide(c *fiber.Ctx, action domain.Action) error {
	ctx := c.UserContext()
	actor := h.actor(ctx)
	if err := actor.AuthorizeDecision(); err != nil {
		return authorizationError(c, err, "Approver profile required")
	}
	var reason string
	if action == domain.Reject && len(c.Body()) != 0 {
		var body struct {
			Reason string `json:"reason"`
		}
		if !c.Is("json") || c.BodyParser(&body) != nil {
			return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
		}
		reason = body.Reason
	}
	decision, err := h.useCases.Decide(ctx, actor, c.Params("id"), action, reason)
	switch {
	case errors.Is(err, app.ErrRequestNotFound):
		return respondError(c, fiber.StatusNotFound, "not_found", "Request not found")
	case errors.Is(err, domain.ErrSelfApproval):
		return respondError(c, fiber.StatusForbidden, "forbidden", "Requesters cannot approve their own requests")
	case errors.Is(err, domain.ErrDecisionConflict):
		return respondError(c, fiber.StatusConflict, "conflict", "Decision conflicts with a recorded decision or the request status")
	case err != nil:
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot record decision")
	}
	return c.JSON(decisionResponse(decision))
}

type executionResponse struct {
	RequestID  string        `json:"request_id"`
	ExecutorID string        `json:"executor_id"`
	Note       string        `json:"note,omitempty"`
	Status     domain.Status `json:"status"`
	CreatedAt  time.Time     `json:"created_at"`
}

func (h *Handler) Execute(c *fiber.Ctx) error {
	ctx := c.UserContext()
	actor := h.actor(ctx)
	if err := actor.AuthorizeExecution(); err != nil {
		return authorizationError(c, err, "Executor profile required")
	}
	var body struct {
		Note string `json:"note"`
	}
	if len(c.Body()) != 0 && (!c.Is("json") || c.BodyParser(&body) != nil) {
		return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
	}
	execution, err := h.useCases.Execute(ctx, actor, c.Params("id"), body.Note)
	switch {
	case errors.Is(err, app.ErrRequestNotFound):
		return respondError(c, fiber.StatusNotFound, "not_found", "Request not found")
	case errors.Is(err, domain.ErrSelfExecution):
		return respondError(c, fiber.StatusForbidden, "forbidden", "Requesters and approvers cannot execute the same request")
	case errors.Is(err, domain.ErrExecutionConflict):
		return respondError(c, fiber.StatusConflict, "conflict", "Execution conflicts with a recorded execution or the request status")
	case err != nil:
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot record execution")
	}
	return c.JSON(executionResponse(execution))
}

func authorizationError(c *fiber.Ctx, err error, forbiddenMessage string) error {
	if errors.Is(err, app.ErrUnauthenticated) {
		return respondError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
	}
	return respondError(c, fiber.StatusForbidden, "forbidden", forbiddenMessage)
}

func respondError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": fiber.Map{"code": code, "message": message, "details": fiber.Map{}}})
}

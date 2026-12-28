package financialhttp

import (
	"context"
	"errors"
	"strconv"

	app "ce-transactions/internal/application/financial"
	domain "ce-transactions/internal/domain/financial"
	"github.com/gofiber/fiber/v2"
)

type queries interface {
	Get(context.Context, app.Actor, string) (domain.Request, error)
	List(context.Context, app.Actor, app.Page) (app.RequestPage, error)
	ApprovalQueue(context.Context, app.Actor, app.Page) (app.RequestPage, error)
	ExecutionQueue(context.Context, app.Actor, app.Page) (app.RequestPage, error)
}

type QueryHandler struct {
	queries queries
	actor   func(context.Context) app.Actor
}

func NewQueryHandler(queries queries, actor func(context.Context) app.Actor) *QueryHandler {
	return &QueryHandler{queries: queries, actor: actor}
}

type pageResponse struct {
	Items    []requestResponse `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

func (h *QueryHandler) Get(c *fiber.Ctx) error {
	ctx := c.UserContext()
	request, err := h.queries.Get(ctx, h.actor(ctx), c.Params("id"))
	if err != nil {
		return queryError(c, err)
	}
	return c.JSON(newRequestResponse(request))
}

func (h *QueryHandler) List(c *fiber.Ctx) error { return h.list(c, h.queries.List) }

func (h *QueryHandler) ApprovalQueue(c *fiber.Ctx) error { return h.list(c, h.queries.ApprovalQueue) }

func (h *QueryHandler) ExecutionQueue(c *fiber.Ctx) error { return h.list(c, h.queries.ExecutionQueue) }

func (h *QueryHandler) list(c *fiber.Ctx, query func(context.Context, app.Actor, app.Page) (app.RequestPage, error)) error {
	number, numberErr := strconv.Atoi(c.Query("page", "1"))
	size, sizeErr := strconv.Atoi(c.Query("page_size", strconv.Itoa(app.DefaultPageSize)))
	if numberErr != nil || sizeErr != nil {
		return queryError(c, app.ErrInvalidPage)
	}
	ctx := c.UserContext()
	result, err := query(ctx, h.actor(ctx), app.Page{Number: number, Size: size})
	if err != nil {
		return queryError(c, err)
	}
	items := make([]requestResponse, 0, len(result.Requests))
	for _, request := range result.Requests {
		items = append(items, newRequestResponse(request))
	}
	return c.JSON(pageResponse{Items: items, Total: result.Total, Page: number, PageSize: size})
}

func queryError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, app.ErrUnauthenticated), errors.Is(err, app.ErrForbidden):
		return authorizationError(c, err, "Profile not allowed to consult these requests")
	case errors.Is(err, app.ErrRequestNotFound):
		return respondError(c, fiber.StatusNotFound, "not_found", "Request not found")
	case errors.Is(err, app.ErrInvalidPage):
		return respondError(c, fiber.StatusBadRequest, "validation_error", "Provide a positive page and a page_size from 1 to 100")
	default:
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot read requests")
	}
}

package accesshttp

import (
	"errors"
	"strconv"

	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"
	"github.com/gofiber/fiber/v2"
)

func requireAdmin(c *fiber.Ctx) error {
	if err := app.AuthorizeAdministrator(UserFromContext(c.UserContext())); err != nil {
		return writeError(c, fiber.StatusForbidden, "forbidden", "Administrator required")
	}
	return c.Next()
}

func (s *Server) listUsers(c *fiber.Ctx) error {
	page, pageErr := strconv.Atoi(c.Query("page", "1"))
	size, sizeErr := strconv.Atoi(c.Query("page_size", "20"))
	if pageErr != nil || sizeErr != nil {
		return writeError(c, 400, "validation_error", "Invalid filters or pagination")
	}
	ctx := c.UserContext()
	result, err := s.service.ListUsers(ctx, UserFromContext(ctx), app.ListQuery{
		Page: page, PageSize: size, Status: domain.UserStatus(c.Query("status")), Profile: c.Query("profile"), Search: c.Query("search"),
	})
	switch {
	case errors.Is(err, domain.ErrValidation):
		return writeError(c, 400, "validation_error", "Invalid filters or pagination")
	case err != nil:
		return writeError(c, 500, "internal_error", "Cannot list users")
	}
	items := make([]fiber.Map, 0, len(result.Users))
	for _, u := range result.Users {
		item := userResponse(u)
		if u.Profiles == nil {
			item["profiles"] = []string{}
		}
		if u.ValidatedAt == nil {
			item["validated_at"] = nil
			item["validated_by"] = nil
		}
		items = append(items, item)
	}
	return c.JSON(fiber.Map{"items": items, "total": result.Total, "page": page, "page_size": size})
}

func (s *Server) changeUser(action domain.UserAction) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var body struct {
			Profiles []string `json:"profiles"`
		}
		if action == domain.ValidateUser && c.BodyParser(&body) != nil {
			return writeError(c, 400, "validation_error", "Invalid request")
		}
		ctx := c.UserContext()
		u, err := s.service.ChangeUser(ctx, UserFromContext(ctx), c.Params("id"), action, body.Profiles)
		switch {
		case errors.Is(err, domain.ErrValidation):
			return writeError(c, 400, "validation_error", "Valid profiles required")
		case errors.Is(err, app.ErrUserNotFound):
			return writeError(c, 404, "not_found", "User not found")
		case errors.Is(err, domain.ErrConflict):
			return writeError(c, 409, "conflict", "Invalid status transition")
		case err != nil:
			return writeError(c, 500, "internal_error", "Cannot update user")
		}
		result := fiber.Map{"id": u.ID, "status": u.Status}
		if action != domain.DeactivateUser {
			result["profiles"] = u.Profiles
		}
		if action == domain.ValidateUser {
			result["validated_at"] = u.ValidatedAt
			result["validated_by"] = u.ValidatedBy
		}
		return c.JSON(result)
	}
}

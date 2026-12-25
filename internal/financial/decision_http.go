package financial

import (
	"errors"
	"slices"
	"strings"

	"ce-transactions/internal/access"
	"github.com/gofiber/fiber/v2"
)

func (s *Store) Approve(c *fiber.Ctx) error {
	return s.handleDecision(c, approveAction)
}

func (s *Store) Reject(c *fiber.Ctx) error {
	return s.handleDecision(c, rejectAction)
}

func (s *Store) handleDecision(c *fiber.Ctx, action string) error {
	user := access.UserFromContext(c.UserContext())
	if user == nil {
		return respondError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
	}
	if !slices.Contains(user.Profiles, "approver") {
		return respondError(c, fiber.StatusForbidden, "forbidden", "Approver profile required")
	}
	var reason string
	if action == rejectAction && len(c.Body()) != 0 {
		var input struct {
			Reason string `json:"reason"`
		}
		if !c.Is("json") || c.BodyParser(&input) != nil {
			return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
		}
		reason = strings.TrimSpace(input.Reason)
	}
	decision, err := s.Decide(c.Params("id"), user.ID, action, reason)
	switch {
	case errors.Is(err, errRequestNotFound):
		return respondError(c, fiber.StatusNotFound, "not_found", "Request not found")
	case errors.Is(err, errDecisionConflict):
		return respondError(c, fiber.StatusConflict, "conflict", "Decision conflicts with a recorded decision or the request status")
	case err != nil:
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot record decision")
	default:
		return c.JSON(decision)
	}
}

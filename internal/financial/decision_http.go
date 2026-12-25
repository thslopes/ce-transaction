package financial

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"ce-transactions/internal/access"
	"github.com/gofiber/fiber/v2"
)

func (s *Store) Approve(limits map[string]int64) fiber.Handler {
	return s.handleDecision(limits, approveAction)
}

func (s *Store) Reject(limits map[string]int64) fiber.Handler {
	return s.handleDecision(limits, rejectAction)
}

func (s *Store) handleDecision(limits map[string]int64, action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		user := access.UserFromContext(c.UserContext())
		if user == nil {
			return respondError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
		}
		limit := limits[user.ID]
		if !slices.Contains(user.Profiles, "approver") || limit <= 0 {
			return respondError(c, fiber.StatusForbidden, "forbidden", "Approver profile and configured limit required")
		}
		var reason string
		if action == rejectAction {
			var input struct {
				Reason string `json:"reason"`
			}
			if !c.Is("json") || c.BodyParser(&input) != nil {
				return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
			}
			reason = strings.TrimSpace(input.Reason)
			if reason == "" || utf8.RuneCountInString(reason) > 1000 {
				return respondError(c, fiber.StatusBadRequest, "validation_error", "Provide a rejection reason up to 1000 characters")
			}
		}
		decision, err := s.Decide(c.Params("id"), user.ID, limit, action, reason)
		switch {
		case errors.Is(err, errRequestNotFound):
			return respondError(c, fiber.StatusNotFound, "not_found", "Request not found")
		case errors.Is(err, errIneligible):
			return respondError(c, fiber.StatusForbidden, "forbidden", "Approver is ineligible for this request")
		case errors.Is(err, errDecisionConflict):
			return respondError(c, fiber.StatusConflict, "conflict", "Decision conflicts with a recorded decision or the request status")
		case err != nil:
			return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot record decision")
		default:
			return c.JSON(decision)
		}
	}
}

package financial

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ce-transactions/internal/access"
	"github.com/gofiber/fiber/v2"
)

func (s *Store) HandleCreate(c *fiber.Ctx) error {
	user := access.UserFromContext(c.UserContext())
	if user == nil {
		return respondError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
	}
	if !slices.Contains(user.Profiles, "requester") {
		return respondError(c, fiber.StatusForbidden, "forbidden", "Requester profile required")
	}

	key := c.Get("Idempotency-Key")
	if key == "" || len(key) > 128 || strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == ',' }) >= 0 {
		return respondError(c, fiber.StatusBadRequest, "validation_error", "A valid Idempotency-Key header is required")
	}
	var input Input
	if !c.Is("json") || c.BodyParser(&input) != nil {
		return respondError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be JSON")
	}
	input.Beneficiary = strings.TrimSpace(input.Beneficiary)
	input.Description = strings.TrimSpace(input.Description)
	if input.AmountCents <= 0 || input.Beneficiary == "" || utf8.RuneCountInString(input.Beneficiary) > 200 ||
		input.Description == "" || utf8.RuneCountInString(input.Description) > 1000 {
		return respondError(c, fiber.StatusBadRequest, "validation_error", "Provide a positive amount in cents, a beneficiary up to 200 characters, and a description up to 1000 characters")
	}

	request, created, err := s.Create(user.ID, key, input)
	if errors.Is(err, errConflict) {
		return respondError(c, fiber.StatusConflict, "conflict", "Idempotency key already used for different request data")
	}
	if err != nil {
		return respondError(c, fiber.StatusInternalServerError, "internal_error", "Cannot create request")
	}
	if created {
		c.Status(fiber.StatusCreated)
	}
	return c.JSON(request)
}

func respondError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": fiber.Map{"code": code, "message": message, "details": fiber.Map{}}})
}

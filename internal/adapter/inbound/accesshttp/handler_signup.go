package accesshttp

import (
	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"
	"errors"

	"github.com/gofiber/fiber/v2"
)

func (s *Server) handleSignup(c *fiber.Ctx) error {
	var request struct {
		Token                string `json:"token"`
		Name                 string `json:"name"`
		Email                string `json:"email"`
		Phone                string `json:"phone"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
	}
	if err := c.BodyParser(&request); err != nil {
		return writeError(c, fiber.StatusBadRequest, "invalid_request", "Request body must be valid JSON")
	}
	user, err := s.service.RegisterUser(c.UserContext(), app.Registration(request))
	if err != nil {
		switch {
		case errors.Is(err, app.ErrInvalidToken):
			return writeError(c, fiber.StatusUnauthorized, "invalid_token", "Registration token is invalid")
		case errors.Is(err, app.ErrExpiredToken):
			return writeError(c, fiber.StatusUnauthorized, "expired_token", "Registration token is expired")
		case errors.Is(err, app.ErrUserAlreadyExists):
			return writeError(c, fiber.StatusConflict, "conflict", "User already exists")
		case errors.Is(err, domain.ErrValidation):
			return writeError(c, fiber.StatusBadRequest, "validation_error", "Request validation failed")
		default:
			return writeError(c, fiber.StatusInternalServerError, "internal_error", "Internal server error")
		}
	}
	response := userResponse(user)
	// Preserve the signup wire format for an account without assigned profiles.
	response["profiles"] = nil
	return writeJSON(c, fiber.StatusCreated, response)
}

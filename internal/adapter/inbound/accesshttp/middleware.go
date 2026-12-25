package accesshttp

import (
	domain "ce-transactions/internal/domain/access"
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func (s *Server) RequireAuthentication(c *fiber.Ctx) error {
	authorization := c.Get("Authorization")
	if !strings.HasPrefix(authorization, "Bearer ") {
		return writeError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
	}
	token := strings.TrimPrefix(authorization, "Bearer ")
	user, err := s.service.AuthenticateToken(c.UserContext(), token)
	if err != nil {
		return writeError(c, fiber.StatusUnauthorized, "unauthorized", "Authentication required")
	}
	c.SetUserContext(context.WithValue(c.UserContext(), userContextKey{}, user))
	return c.Next()
}

type userContextKey struct{}

func UserFromContext(ctx context.Context) *domain.User {
	user, _ := ctx.Value(userContextKey{}).(*domain.User)
	return user
}

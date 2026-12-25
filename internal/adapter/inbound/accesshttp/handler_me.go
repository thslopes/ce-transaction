package accesshttp

import "github.com/gofiber/fiber/v2"

func (s *Server) handleMe(c *fiber.Ctx) error {
	user := UserFromContext(c.UserContext())
	return writeJSON(c, fiber.StatusOK, userResponse(user))
}

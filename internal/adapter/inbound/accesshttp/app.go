package accesshttp

import (
	app "ce-transactions/internal/application/access"
	domain "ce-transactions/internal/domain/access"
	"github.com/gofiber/fiber/v2"
)

type Server struct {
	service *app.Service
	app     *fiber.App
}

func NewServer(router *fiber.App, service *app.Service) *Server {
	server := &Server{
		service: service,
		app:     router,
	}
	server.routes()
	return server
}

func (s *Server) App() *fiber.App {
	return s.app
}

func (s *Server) routes() {
	s.app.Post("/login", s.handleLogin)
	s.app.Post("/signup", s.handleSignup)

	protected := s.app.Group("", s.RequireAuthentication)
	protected.Get("/me", s.handleMe)
	protected.Post("/users/registration-link", s.handleRegistrationLink)
	admin := protected.Group("/users", requireAdmin)
	admin.Get("", s.listUsers)
	admin.Post("/:id/validate", s.changeUser(domain.ValidateUser))
	admin.Post("/:id/deactivate", s.changeUser(domain.DeactivateUser))
	admin.Post("/:id/reactivate", s.changeUser(domain.ReactivateUser))
}

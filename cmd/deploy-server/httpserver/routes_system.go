package httpserver

import (
	"github.com/gofiber/fiber/v2"
)

func (s *Server) CreateSystemGroup(group fiber.Router, serveHome bool) {
	if serveHome {
		group.Get("/", s.Home)
	}
	group.Get("/health", s.Health)
}

// Home
// @Summary Home page
// @Description Returns a plain-text status string, or the built documentation index when static/index.html exists.
// @ID home
// @Tags system
// @Produce plain
// @Success 200 {string} string "deploy-server is running"
// @Router / [get]
func (s *Server) Home(eCtx *fiber.Ctx) error {
	return eCtx.Status(fiber.StatusOK).SendString("deploy-server is running")
}

// Health
// @Summary Liveness probe
// @Description Returns 200 when the HTTP server is running.
// @ID health
// @Tags system
// @Produce plain
// @Success 200 {string} string "OK"
// @Router /health [get]
func (s *Server) Health(eCtx *fiber.Ctx) error {
	return eCtx.SendStatus(fiber.StatusOK)
}

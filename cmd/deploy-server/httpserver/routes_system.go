package httpserver

import (
	"github.com/gofiber/fiber/v2"
)

func (s *Server) CreateSystemGroup(group fiber.Router) {
	group.Get("/", s.Home)
	group.Get("/health", s.Health)
}

func (s *Server) Home(eCtx *fiber.Ctx) error {
	return eCtx.Status(fiber.StatusOK).SendString("deploy-server is running")
}

func (s *Server) Health(eCtx *fiber.Ctx) error {
	return eCtx.SendStatus(fiber.StatusOK)
}

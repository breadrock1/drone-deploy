package httpserver

import (
	"fmt"
	"log/slog"

	"drone-deploy/internal/application/usecase"
	"drone-deploy/internal/shared/kernel"

	"github.com/breadrock1/otlp-go/otlp"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/monitor"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/trace"

	otlppfiber "github.com/breadrock1/otlp-go/pkg/fiber"
)

const (
	HeaderBufferSize   = 8192
	MultipartBodyLimit = 104857600
)

// Server
// @title          deploy-server
// @version        0.0.1
// @description    deploy-server provides HTTP API to manage docker images, containers and release deploys of drone-deploy service.
//
// @tag.name images
// @tag.description APIs to manage docker images
//
// @tag.name containers
// @tag.description APIs to manage containers
//
// @tag.name deploy
// @tag.description Release deploy API
type Server struct {
	tracer trace.Tracer

	docker *usecase.DockerManager
	deploy *usecase.DeployManager

	Server *fiber.App
}

func SetupServer(otlpConfig otlp_go.OtlpConfig, docker *usecase.DockerManager, deploy *usecase.DeployManager) *Server {
	tracer, err := otlp_go.InitTracer(otlpConfig)
	if err != nil {
		slog.Warn("failed to init tracer", slog.String("err", err.Error()))
	}

	serverApp := &Server{
		tracer: tracer,
		docker: docker,
		deploy: deploy,
	}

	serverApp.Server = fiber.New(
		fiber.Config{
			DisableStartupMessage: true,
			ReadBufferSize:        HeaderBufferSize,
			BodyLimit:             MultipartBodyLimit,
		},
	)

	serverApp.initMiddlewares(otlpConfig)

	serverApp.CreateSystemGroup(serverApp.Server)
	serverApp.Server.Get("/monitor", monitor.New())

	api := serverApp.Server.Group("/api")
	api.Get("/swagger/*", swagger.HandlerDefault)

	v1Api := api.Group("/v1")
	instances := v1Api.Group("/instances/:instance_id")
	serverApp.CreateDockerGroup(instances)
	serverApp.CreateDeployGroup(instances)

	return serverApp
}

func (s *Server) Start(config Config) error {
	slog.Info("starting http server", slog.String("address", config.Address))
	if err := s.Server.Listen(config.Address); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	return nil
}

func (s *Server) Shutdown(ctx kernel.Ctx) error {
	slog.Info("http server shutting down")
	return s.Server.ShutdownWithContext(ctx)
}

func (s *Server) initMiddlewares(otlpConfig otlp_go.OtlpConfig) {
	s.Server.Use(cors.New(cors.Config{}))
	s.Server.Use(recover.New())

	s.Server.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))

	s.Server.Use(otlppfiber.PrometheusMeterMiddleware(s.Server, otlpConfig))
	s.Server.Use(otlppfiber.OtlpJaegerTracerMiddleware())

	logger := otlp_go.InitLocalLogger(otlpConfig)
	slog.SetDefault(logger)

	s.Server.Use(otlppfiber.StdoutLoggerMiddleware(otlpConfig))
	if otlpConfig.Logger.EnableLoki {
		s.Server.Use(otlppfiber.RemoteLokiLoggerMiddleware(otlpConfig))
	}
}

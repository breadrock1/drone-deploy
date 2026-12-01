package httpserver

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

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
	indexHtmlFileName  = "index.html"
)

// staticDirPath holds the built mdBook output. It is a variable so tests can
// point it at a temporary directory.
var staticDirPath = "static"

// Server
// @title          deploy-server
// @version        1.0.0
// @description    HTTP API to manage docker images and containers and to release docker-compose services. Business endpoints are scoped by docker instance id; the server can also serve the built mdBook.
// @BasePath       /
// @schemes        http https
//
// @tag.name system
// @tag.description Service liveness and documentation endpoints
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

	hasBook := bookAvailable(staticDirPath)
	if hasBook {
		serverApp.Server.Static("/", staticDirPath, fiber.Static{
			Index:         indexHtmlFileName,
			CacheDuration: 300 * time.Second,
			Compress:      true,
			ByteRange:     true,
			Browse:        false,
		})
	}

	serverApp.initMiddlewares(otlpConfig)

	serverApp.CreateSystemGroup(serverApp.Server, !hasBook)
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

// bookAvailable reports whether dir contains a built mdBook index.
func bookAvailable(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, indexHtmlFileName))
	return err == nil && !info.IsDir()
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

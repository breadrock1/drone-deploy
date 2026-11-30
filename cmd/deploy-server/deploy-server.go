package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/breadrock1/otlp-go/otlp"
	"github.com/joho/godotenv"

	"drone-deploy/cmd"
	"drone-deploy/cmd/deploy-server/httpserver"
	"drone-deploy/internal/application/usecase"

	_ "drone-deploy/docs/swagger"
)

const (
	ShutdownDuration = 10 * time.Second
)

func main() {
	if err := godotenv.Load(".env"); err != nil {
		slog.Warn("failed to load .env file")
	}

	servConfig, err := cmd.InitConfig()
	if err != nil {
		slog.Error("application config loading failed", slog.String("err", err.Error()))
		os.Exit(1)
	}

	logger := otlp_go.InitLocalLogger(servConfig.Otlp)
	slog.SetDefault(logger)

	pool, err := cmd.BuildDockerPool(servConfig.Docker)
	if err != nil {
		slog.Error("failed to init docker instances", slog.String("err", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	dockerManager := usecase.NewDockerManager(pool)
	deployManager := usecase.NewDeployManager(pool)

	httpServer := httpserver.SetupServer(servConfig.Otlp, dockerManager, deployManager)
	go func() {
		if err := httpServer.Start(httpserver.Config{Address: servConfig.Server.Http.Address}); err != nil {
			slog.Error("http server start failed", slog.String("err", err.Error()))
			os.Exit(1)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch

	slog.Warn("received shutdown signal. shutdown server...")

	shutdownCtx, shutdownRelease := context.WithTimeout(context.Background(), ShutdownDuration)
	defer shutdownRelease()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown failed", slog.String("err", err.Error()))
		os.Exit(1)
	}

	time.Sleep(time.Second)

	slog.Info("application has been shutdown successfully")
}

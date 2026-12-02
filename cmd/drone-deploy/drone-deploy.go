package main

import (
	"context"
	"log/slog"
	"os"

	"drone-deploy/cmd/bootstrap"
	"drone-deploy/internal/application/usecase"
	"drone-deploy/internal/shared/kernel"

	"github.com/breadrock1/otlp-go/otlp"
)

func main() {
	servConfig := Execute()
	if servConfig == nil {
		// --help (or any path where the command did not run) returns no config.
		return
	}

	logger := otlp_go.InitLocalLogger(servConfig.Otlp)
	slog.SetDefault(logger)

	pool, err := bootstrap.BuildDockerPool(servConfig.Docker)
	if err != nil {
		slog.Error("failed to init docker instances", slog.String("err", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	ctx := context.Background()
	instanceID := kernel.InstanceID(servConfig.Deploy.InstanceID)
	params := servConfig.Deploy.ToDockerParams()

	deployManager := usecase.NewDeployManager(pool)
	if err := deployManager.ReleaseDeploy(ctx, instanceID, params); err != nil {
		slog.Error("release deploy failed",
			slog.String("instance", string(instanceID)),
			slog.String("service", params.Service),
			slog.String("image", params.Image),
			slog.String("err", err.Error()),
		)
		return
	}

	slog.Info("release deploy finished successfully",
		slog.String("instance", string(instanceID)),
		slog.String("service", params.Service),
		slog.String("image", params.Image),
	)
}

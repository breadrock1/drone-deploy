package main

import (
	"context"
	"log/slog"
	"os"

	"drone-deploy/cmd"
	"drone-deploy/internal/application/usecase"
	"drone-deploy/internal/infrastucture/docker"

	"github.com/breadrock1/otlp-go/otlp"
)

func main() {
	servConfig := cmd.Execute()

	logger := otlp_go.InitLocalLogger(servConfig.Otlp)
	slog.SetDefault(logger)

	client, err := docker.CreateClient(servConfig.Docker)
	if err != nil {
		slog.Error("failed to create docker client", slog.String("err", err.Error()))
		os.Exit(1)
	}

	deployManager := usecase.NewDeployManager(client)
	defer deployManager.CloseClient()

	ctx := context.Background()
	params := servConfig.Deploy.ToDockerParams()

	details, err := deployManager.GetServiceContainersInfo(ctx, params)
	if err != nil {
		slog.Error("failed to get container details",
			slog.String("project", params.Project),
			slog.String("service", params.Service),
			slog.String("image", params.Image),
			slog.String("err", err.Error()),
		)

		return
	}

	slog.Info("start rolling update containers based on image",
		slog.String("project", params.Project),
		slog.String("service", params.Service),
		slog.String("image", params.Image),
	)

	err = deployManager.Deploy(ctx, params, details)
	if err == nil {
		slog.Info("deploy has been finished successfully")
		return
	}

	slog.Warn("rolling update containers failed",
		slog.String("project", params.Project),
		slog.String("service", params.Service),
		slog.String("image", params.Image),
		slog.String("err", err.Error()),
	)

	rollbackParams := deployManager.BuildRollbackParams(params, details)
	details, err = deployManager.GetServiceContainersInfo(ctx, params)
	if err != nil {
		slog.Error("failed to get container details",
			slog.String("project", params.Project),
			slog.String("service", params.Service),
			slog.String("image", params.Image),
			slog.String("err", err.Error()),
		)
	}

	slog.Info("starting rollback",
		slog.String("project", params.Project),
		slog.String("service", params.Service),
		slog.String("image", params.Image),
	)

	err = deployManager.Rollback(ctx, rollbackParams, details)
	if err != nil {
		slog.Error("failed to rollback container based on image",
			slog.String("project", rollbackParams.Project),
			slog.String("service", rollbackParams.Service),
			slog.String("image", rollbackParams.Image),
			slog.String("err", err.Error()),
		)
	}
}

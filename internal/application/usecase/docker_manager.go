package usecase

import (
	"fmt"
	"sync"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
)

type DockerManager struct {
	Manager       manager.IDeployManager
	deployManager *DeployManager

	// mu serializes release deploys: concurrent /release requests must not
	// remove/recreate the same compose containers in parallel.
	mu sync.Mutex
}

func NewDockerManager(manager manager.IDeployManager) *DockerManager {
	return &DockerManager{
		Manager:       manager,
		deployManager: NewDeployManager(manager),
	}
}

func (dm *DockerManager) CloseClient() {
	dm.deployManager.CloseClient()
}

func (dm *DockerManager) GetImages(ctx kernel.Ctx) ([]kernel.ImageSummary, error) {
	return dm.Manager.GetImages(ctx)
}

func (dm *DockerManager) AddImage(ctx kernel.Ctx, imageTag kernel.ImageTag) error {
	return dm.Manager.PullImage(ctx, imageTag)
}

func (dm *DockerManager) GetContainers(ctx kernel.Ctx) ([]manager.ContainerInfo, error) {
	return dm.Manager.ListContainers(ctx)
}

func (dm *DockerManager) RestartContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	return dm.Manager.RestartContainer(ctx, containerID)
}

func (dm *DockerManager) ReleaseDeploy(ctx kernel.Ctx, par manager.DeployParams) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	details, err := dm.deployManager.GetServiceContainersInfo(ctx, par)
	if err != nil {
		return fmt.Errorf("failed to get service containers: %w", err)
	}

	err = dm.deployManager.Deploy(ctx, par, details)
	if err == nil {
		return nil
	}

	rollbackParams := dm.deployManager.BuildRollbackParams(par, details)
	details, err = dm.deployManager.GetServiceContainersInfo(ctx, par)
	if err != nil {
		return fmt.Errorf("failed to get service containers for rollback: %w", err)
	}

	err = dm.deployManager.Rollback(ctx, rollbackParams, details)
	if err != nil {
		return fmt.Errorf("failed to rollback release deploy: %w", err)
	}

	return nil
}

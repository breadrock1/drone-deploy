package usecase

import (
	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
)

// DockerManager exposes the docker API surface (images, containers, restart)
// to the HTTP server. Every method resolves its connection from a shared pool
// by instance id.
type DockerManager struct {
	pool *manager.Pool
}

func NewDockerManager(pool *manager.Pool) *DockerManager {
	return &DockerManager{
		pool: pool,
	}
}

func (dm *DockerManager) GetImages(ctx kernel.Ctx, instanceID kernel.InstanceID) ([]kernel.ImageSummary, error) {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return nil, err
	}
	return m.GetImages(ctx)
}

func (dm *DockerManager) AddImage(ctx kernel.Ctx, instanceID kernel.InstanceID, imageTag kernel.ImageTag) error {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return err
	}
	return m.PullImage(ctx, imageTag)
}

func (dm *DockerManager) GetContainers(ctx kernel.Ctx, instanceID kernel.InstanceID) ([]manager.ContainerInfo, error) {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return nil, err
	}
	return m.ListContainers(ctx)
}

func (dm *DockerManager) RestartContainer(ctx kernel.Ctx, instanceID kernel.InstanceID, containerID kernel.ContainerID) error {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return err
	}
	return m.RestartContainer(ctx, containerID)
}

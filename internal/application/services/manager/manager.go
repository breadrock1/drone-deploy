package manager

import (
	"drone-deploy/internal/shared/kernel"
)

type IDeployManager interface {
	IRegistryManager
	IServiceManager
	IContainerManager

	CloseClient()
}

type IRegistryManager interface {
	PullImage(ctx kernel.Ctx, imageTag kernel.ImageTag) error
	GetImages(ctx kernel.Ctx) ([]kernel.ImageSummary, error)
}

type IServiceManager interface {
	GetContainers(ctx kernel.Ctx, service kernel.ServiceName) ([]ContainerInfo, error)
	ListContainers(ctx kernel.Ctx) ([]ContainerInfo, error)
}

type IContainerManager interface {
	GetDetails(ctx kernel.Ctx, containerID kernel.ContainerID) (kernel.ContainerDetailsEntity, error)
	StopContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error
	RemoveContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error
	BuildContainer(ctx kernel.Ctx, imageTag kernel.ImageTag, settings kernel.ContainerDetails) (kernel.ContainerID, error)
	StartContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error
	CheckStatus(ctx kernel.Ctx, containerID kernel.ContainerID) error
	RestartContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error
}

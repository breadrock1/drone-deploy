package manager

import "drone-deploy/internal/shared/kernel"

type DeployParams struct {
	Project   string
	Service   string
	Container string
	Image     string
}

type ContainerInfo struct {
	ContainerID   kernel.ContainerID
	ContainerName kernel.ContainerName
	ImageID       kernel.ImageID
	ImageTag      kernel.ImageTag
}

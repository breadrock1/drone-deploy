package docker

import (
	"drone-deploy/internal/application/services/manager"

	"github.com/docker/docker/api/types/container"
)

func IntoContainerInfo(summary []container.Summary) []manager.ContainerInfo {
	contInfo := make([]manager.ContainerInfo, len(summary))
	for index, cont := range summary {
		contInfo[index] = manager.ContainerInfo{
			ContainerID:   cont.ID,
			ContainerName: cont.Names[0],
			ImageID:       cont.ImageID,
			ImageTag:      cont.Image,
		}
	}

	return contInfo
}

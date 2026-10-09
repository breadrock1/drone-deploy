package form

import (
	"drone-deploy/internal/application/services/manager"

	"github.com/docker/docker/api/types/image"
)

type AddImageForm struct {
	Tag string `json:"tag" example:"dev.sova.local:5000/some-app:1.0.0"`
}

type DeployForm struct {
	Project   string `json:"project"`
	Service   string `json:"service"`
	Container string `json:"container"`
	Image     string `json:"image"`
}

func (d *DeployForm) ToDeployParams() manager.DeployParams {
	return manager.DeployParams{
		Project:   d.Project,
		Service:   d.Service,
		Container: d.Container,
		Image:     d.Image,
	}
}

type ImageSchema struct {
	ID         string   `json:"id"`
	RepoTags   []string `json:"repo_tags"`
	Size       int64    `json:"size"`
	Created    int64    `json:"created"`
	Containers int64    `json:"containers"`
}

func ImageFromSummary(imageSummary image.Summary) ImageSchema {
	return ImageSchema{
		ID:         imageSummary.ID,
		RepoTags:   imageSummary.RepoTags,
		Size:       imageSummary.Size,
		Created:    imageSummary.Created,
		Containers: imageSummary.Containers,
	}
}

type ContainerSchema struct {
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
	ImageID       string `json:"image_id"`
	ImageTag      string `json:"image_tag"`
}

func ContainerFromInfo(contInfo manager.ContainerInfo) ContainerSchema {
	return ContainerSchema{
		ContainerID:   contInfo.ContainerID,
		ContainerName: contInfo.ContainerName,
		ImageID:       contInfo.ImageID,
		ImageTag:      contInfo.ImageTag,
	}
}

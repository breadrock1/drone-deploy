package form

import (
	"drone-deploy/internal/application/services/manager"

	"github.com/docker/docker/api/types/image"
)

type AddImageForm struct {
	Tag string `json:"tag" example:"dev.sova.local:5000/some-app:1.0.0"`
}

type DeployForm struct {
	Project   string `json:"project" example:"shop"`
	Service   string `json:"service" example:"web"`
	Container string `json:"container" example:"app"`
	Image     string `json:"image" example:"dev.sova.local:5000/shop-web:1.0.0"`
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
	ID         string   `json:"id" example:"sha256:abc123"`
	RepoTags   []string `json:"repo_tags"`
	Size       int64    `json:"size" example:"123456789"`
	Created    int64    `json:"created" example:"1700000000"`
	Containers int64    `json:"containers" example:"1"`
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
	ContainerID   string `json:"container_id" example:"3f2a1b"`
	ContainerName string `json:"container_name" example:"/shop-web-1"`
	ImageID       string `json:"image_id" example:"sha256:abc123"`
	ImageTag      string `json:"image_tag" example:"dev.sova.local:5000/shop-web:1.0.0"`
}

func ContainerFromInfo(contInfo manager.ContainerInfo) ContainerSchema {
	return ContainerSchema{
		ContainerID:   contInfo.ContainerID,
		ContainerName: contInfo.ContainerName,
		ImageID:       contInfo.ImageID,
		ImageTag:      contInfo.ImageTag,
	}
}

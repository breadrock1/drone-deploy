package usecase

import (
	"fmt"
	"slices"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
)

type DeployManager struct {
	Manager manager.IDeployManager
}

func NewDeployManager(manager manager.IDeployManager) *DeployManager {
	return &DeployManager{Manager: manager}
}

func (dm *DeployManager) CloseClient() {
	dm.Manager.CloseClient()
}

func (dm *DeployManager) GetServiceContainersInfo(ctx kernel.Ctx, par manager.DeployParams) ([]kernel.ContainerDetailsEntity, error) {
	containers, err := dm.Manager.GetContainers(ctx, par.Service)
	if err != nil {
		return nil, fmt.Errorf("failed to get service containers: %w", err)
	}

	details := make([]kernel.ContainerDetailsEntity, len(containers))
	for index, container := range containers {
		contDetails, err := dm.Manager.GetDetails(ctx, container.ContainerID)
		if err != nil {
			return nil, fmt.Errorf("failed to get container details: %w", err)
		}

		details[index] = contDetails
	}

	return details, nil
}

func (dm *DeployManager) Deploy(ctx kernel.Ctx, par manager.DeployParams, details []kernel.ContainerDetailsEntity) error {
	err := dm.Manager.PullImage(ctx, par.Image)
	if err != nil {
		return fmt.Errorf("failed to pull image: %w", err)
	}

	for _, contDetails := range details {
		err = dm.Manager.RemoveContainer(ctx, contDetails.ID)
		if err != nil {
			return fmt.Errorf("failed to remove container: %w", err)
		}

		settings := kernel.FromContainerInspect(contDetails)
		newContainerID, err := dm.Manager.BuildContainer(ctx, par.Image, settings)
		if err != nil {
			return fmt.Errorf("failed to build container: %w", err)
		}

		err = dm.Manager.StartContainer(ctx, newContainerID)
		if err != nil {
			return fmt.Errorf("failed to start new container image %s: %w", newContainerID, err)
		}

		err = dm.Manager.CheckStatus(ctx, newContainerID)
		if err != nil {
			return fmt.Errorf("failed to check container health: %w", err)
		}
	}

	return nil
}

func (dm *DeployManager) BuildRollbackParams(par manager.DeployParams, details []kernel.ContainerDetailsEntity) manager.DeployParams {
	previousImage := details[0].Config.Image
	oldImgParams := manager.DeployParams{
		Image:     previousImage,
		Project:   par.Project,
		Service:   par.Service,
		Container: par.Container,
	}

	return oldImgParams
}

func (dm *DeployManager) Rollback(ctx kernel.Ctx, par manager.DeployParams, details []kernel.ContainerDetailsEntity) error {
	details = slices.DeleteFunc(details, func(s kernel.ContainerDetailsEntity) bool {
		return par.Image == s.Image
	})

	err := dm.Deploy(ctx, par, details)
	if err != nil {
		return fmt.Errorf("failed to deploy old image containers: %w", err)
	}

	return nil
}

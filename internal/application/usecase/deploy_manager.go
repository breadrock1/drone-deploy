package usecase

import (
	"fmt"
	"slices"
	"sync"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
)

// DeployManager owns the release-deploy orchestration (get-containers → deploy
// → rollback). All methods resolve their docker connection from a shared pool
// by instance id.
type DeployManager struct {
	pool *manager.Pool

	// mu serializes release deploys globally across all instances: concurrent
	// release requests must not remove/recreate the same containers in parallel.
	mu sync.Mutex
}

func NewDeployManager(pool *manager.Pool) *DeployManager {
	return &DeployManager{
		pool: pool,
	}
}

func (dm *DeployManager) GetServiceContainersInfo(ctx kernel.Ctx, instanceID kernel.InstanceID, par manager.DeployParams) ([]kernel.ContainerDetailsEntity, error) {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return nil, err
	}

	containers, err := m.GetContainers(ctx, par.Service)
	if err != nil {
		return nil, fmt.Errorf("failed to get service containers: %w", err)
	}

	details := make([]kernel.ContainerDetailsEntity, len(containers))
	for index, container := range containers {
		contDetails, err := m.GetDetails(ctx, container.ContainerID)
		if err != nil {
			return nil, fmt.Errorf("failed to get container details: %w", err)
		}
		details[index] = contDetails
	}

	return details, nil
}

func (dm *DeployManager) Deploy(ctx kernel.Ctx, instanceID kernel.InstanceID, par manager.DeployParams, details []kernel.ContainerDetailsEntity) error {
	m, err := dm.pool.Get(instanceID)
	if err != nil {
		return err
	}

	if err := m.PullImage(ctx, par.Image); err != nil {
		return fmt.Errorf("failed to pull image: %w", err)
	}

	for _, contDetails := range details {
		if err := m.RemoveContainer(ctx, contDetails.ID); err != nil {
			return fmt.Errorf("failed to remove container: %w", err)
		}

		settings := kernel.FromContainerInspect(contDetails)
		newContainerID, err := m.BuildContainer(ctx, par.Image, settings)
		if err != nil {
			return fmt.Errorf("failed to build container: %w", err)
		}

		if err := m.StartContainer(ctx, newContainerID); err != nil {
			return fmt.Errorf("failed to start new container image %s: %w", newContainerID, err)
		}

		if err := m.CheckStatus(ctx, newContainerID); err != nil {
			return fmt.Errorf("failed to check container health: %w", err)
		}
	}

	return nil
}

// BuildRollbackParams builds deploy parameters pointing at the image the
// containers were running before the release. instanceID is accepted for
// signature uniformity; the method is pure and does not touch the pool.
func (dm *DeployManager) BuildRollbackParams(instanceID kernel.InstanceID, par manager.DeployParams, details []kernel.ContainerDetailsEntity) manager.DeployParams {
	if len(details) == 0 || details[0].Config == nil {
		// There is no meaningful previous image to roll back to (e.g. the
		// docker lookup matched zero containers). Keeping the caller's image
		// makes a rollback a no-op instead of panicking on details[0].
		return manager.DeployParams{
			Project:   par.Project,
			Service:   par.Service,
			Container: par.Container,
			Image:     par.Image,
		}
	}

	previousImage := details[0].Config.Image

	return manager.DeployParams{
		Image:     previousImage,
		Project:   par.Project,
		Service:   par.Service,
		Container: par.Container,
	}
}

func (dm *DeployManager) Rollback(ctx kernel.Ctx, instanceID kernel.InstanceID, par manager.DeployParams, details []kernel.ContainerDetailsEntity) error {
	details = slices.DeleteFunc(details, func(s kernel.ContainerDetailsEntity) bool {
		return par.Image == s.Image
	})

	if err := dm.Deploy(ctx, instanceID, par, details); err != nil {
		return fmt.Errorf("failed to deploy old image containers: %w", err)
	}

	return nil
}

// ReleaseDeploy runs the whole release flow for one docker instance
// (get-containers → deploy → rollback on failure). Concurrent releases are
// serialized by mu. On a deploy failure with a successful rollback it returns
// nil (the service is back on the previous image).
func (dm *DeployManager) ReleaseDeploy(ctx kernel.Ctx, instanceID kernel.InstanceID, par manager.DeployParams) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	details, err := dm.GetServiceContainersInfo(ctx, instanceID, par)
	if err != nil {
		return fmt.Errorf("failed to get service containers: %w", err)
	}

	if err := dm.Deploy(ctx, instanceID, par, details); err != nil {
		// The deploy matched no containers: nothing was modified except possibly
		// the image pull, so there is nothing to roll back — surface the deploy
		// error as-is instead of crashing on details[0].
		if len(details) == 0 {
			return err
		}

		rollbackParams := dm.BuildRollbackParams(instanceID, par, details)

		rollbackDetails, getErr := dm.GetServiceContainersInfo(ctx, instanceID, par)
		if getErr != nil {
			return fmt.Errorf("failed to get service containers for rollback: %w", getErr)
		}

		if rollbackErr := dm.Rollback(ctx, instanceID, rollbackParams, rollbackDetails); rollbackErr != nil {
			return fmt.Errorf("failed to rollback release deploy: %w", rollbackErr)
		}

		return nil
	}

	return nil
}

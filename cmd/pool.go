package cmd

import (
	"fmt"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/infrastucture/docker"
	"drone-deploy/internal/shared/kernel"
)

// BuildDockerPool creates a docker client per configured instance and
// registers it in a pool under its instance id.
func BuildDockerPool(dockerConf DockerConfig) (*manager.Pool, error) {
	pool := manager.NewPool()
	for _, instance := range dockerConf.Instances {
		client, err := docker.CreateClient(instance.Config)
		if err != nil {
			return nil, fmt.Errorf("failed to create a client for docker instance %q: %w", instance.ID, err)
		}
		pool.Register(kernel.InstanceID(instance.ID), client)
	}
	return pool, nil
}

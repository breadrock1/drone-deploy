package bootstrap

import (
	"fmt"

	"drone-deploy/cmd/config"
	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/infrastucture/docker"
)

// BuildDockerPool creates a docker client per configured instance and
// registers it in a pool under its instance id.
func BuildDockerPool(dockerConf config.DockerConfig) (*manager.Pool, error) {
	pool := manager.NewPool()
	for _, instance := range dockerConf.Instances {
		client, err := docker.CreateClient(instance.Config)
		if err != nil {
			return nil, fmt.Errorf("failed to create a client for docker instance %q: %w", instance.ID, err)
		}
		pool.Register(instance.ID, client)
	}
	return pool, nil
}

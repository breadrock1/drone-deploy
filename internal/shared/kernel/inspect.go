package kernel

import (
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

// ContainerDetailsEntity temporary solution to escape large mappings.
type ContainerDetailsEntity = container.InspectResponse

type ContainerDetails struct {
	ContainerID   ContainerID
	ContainerName ContainerName
	ImageTag      ImageTag
	Status        string
	Command       []string
	Entrypoint    []string
	EnvVars       []string
	Labels        map[string]string

	// TODO: correct decompose structures
	PortBindings nat.PortMap
	Mounts       []mount.Mount
	NetworkMode  container.NetworkMode
	Networks     map[string]*network.EndpointSettings
}

func FromContainerInspect(inspect container.InspectResponse) ContainerDetails {
	mounts := make([]mount.Mount, len(inspect.Mounts))
	for index, mountItem := range inspect.Mounts {
		mounts[index] = mount.Mount{
			Type:     mountItem.Type,
			Source:   mountItem.Source,
			Target:   mountItem.Destination,
			ReadOnly: mountItem.RW,
		}
	}

	settings := ContainerDetails{
		ContainerID:   inspect.ID,
		ContainerName: inspect.Name,
		ImageTag:      inspect.Image,
		Command:       inspect.Config.Cmd,
		Entrypoint:    inspect.Config.Entrypoint,
		EnvVars:       inspect.Config.Env,
		Labels:        inspect.Config.Labels,
		NetworkMode:   inspect.HostConfig.NetworkMode,
		Networks:      inspect.NetworkSettings.Networks,
		PortBindings:  inspect.NetworkSettings.Ports,
		Status:        inspect.State.Status,
		Mounts:        mounts,
	}

	return settings
}

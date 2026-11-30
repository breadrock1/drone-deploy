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
			ReadOnly: !mountItem.RW, // MountPoint.RW means "mounted read-write"
		}
	}

	// A live daemon always populates these, but a partial response must not
	// crash the rollover. inspect.ID/HostConfig/State are promoted from the
	// embedded *ContainerJSONBase, so the base pointer itself must be checked
	// first — any such access dereferences it.
	var (
		containerID   ContainerID
		containerName ContainerName
		imageTag      ImageTag
		networkMode   container.NetworkMode
		status        string
	)
	if inspect.ContainerJSONBase != nil {
		containerID = inspect.ContainerJSONBase.ID
		containerName = inspect.ContainerJSONBase.Name
		imageTag = inspect.ContainerJSONBase.Image
		status = inspectStateStatus(inspect.State)
		if inspect.HostConfig != nil {
			networkMode = inspect.HostConfig.NetworkMode
		}
	}

	var (
		networks     map[string]*network.EndpointSettings
		portBindings nat.PortMap
	)
	if inspect.NetworkSettings != nil {
		networks = inspect.NetworkSettings.Networks
		portBindings = inspect.NetworkSettings.Ports
	}

	settings := ContainerDetails{
		ContainerID:   containerID,
		ContainerName: containerName,
		ImageTag:      imageTag,
		NetworkMode:   networkMode,
		Networks:      networks,
		Status:        status,
		PortBindings:  portBindings,
		Mounts:        mounts,
	}

	if inspect.Config != nil {
		settings.Command = inspect.Config.Cmd
		settings.Entrypoint = inspect.Config.Entrypoint
		settings.EnvVars = inspect.Config.Env
		settings.Labels = inspect.Config.Labels
	}

	return settings
}

func inspectStateStatus(state *container.State) string {
	if state == nil {
		return ""
	}
	return state.Status
}

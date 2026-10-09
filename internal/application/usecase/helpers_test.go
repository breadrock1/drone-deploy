package usecase

import (
	"errors"
	"strings"

	"github.com/docker/docker/api/types/container"

	"drone-deploy/internal/shared/kernel"
)

var errBoom = errors.New("boom")

// inspectEntity returns a kernel.ContainerDetailsEntity (docker InspectResponse)
// with the fields the usecase layer touches populated, so FromContainerInspect
// does not panic on nil sub-structs.
func inspectEntity(id, image string) kernel.ContainerDetailsEntity {
	return kernel.ContainerDetailsEntity{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:         kernel.ContainerID(id),
			Name:       "/" + id,
			Image:      image,
			HostConfig: &container.HostConfig{NetworkMode: "bridge"},
			State:      &container.State{Status: "running"},
		},
		Config:          &container.Config{Image: image, Cmd: []string{"/bin/sh"}},
		NetworkSettings: &container.NetworkSettings{},
	}
}

// containsText reports whether err's text contains the given substring.
func containsText(err error, text string) bool {
	return err != nil && strings.Contains(err.Error(), text)
}

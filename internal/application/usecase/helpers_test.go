package usecase

import (
	"errors"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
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

// newPool registers a single fresh mock of manager.IDeployManager under id and
// returns the pool and the mock. A mock without expectations is fine for
// "unknown instance" tests: AssertExpectations (registered by the mockery
// constructor as a t.Cleanup) trivially passes and gotCallMethods stays empty.
func newPool(t *testing.T, id kernel.InstanceID) (*manager.Pool, *mocks.IDeployManager) {
	t.Helper()
	m := mocks.NewIDeployManager(t)
	pool := manager.NewPool()
	pool.Register(id, m)
	return pool, m
}

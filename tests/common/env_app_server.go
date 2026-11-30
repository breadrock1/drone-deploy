package common

import (
	"io"
	"os"
	"testing"

	otlp_go "github.com/breadrock1/otlp-go/otlp"

	"drone-deploy/cmd/deploy-server/httpserver"
	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
	"drone-deploy/internal/application/usecase"
	"drone-deploy/internal/shared/kernel"

	"github.com/docker/docker/api/types/container"
)

const TestInstanceID = "main"

// TestAppServerEnvironment holds the mocks wired into a freshly built HTTP
// server, mirroring the pattern used by the watchtower test suite.
type TestAppServerEnvironment struct {
	Manager *mocks.IDeployManager
}

// InitTestAppEnvironment builds an environment whose docker manager is a fresh
// mock registered in the pool under TestInstanceID. Server request logging
// (fiber/otlp middleware) is silenced for the duration of the test.
func InitTestAppEnvironment(t *testing.T) *TestAppServerEnvironment {
	t.Helper()
	SilenceStdout(t)
	return &TestAppServerEnvironment{Manager: mocks.NewIDeployManager(t)}
}

// BuildAppServer wires the mocked docker manager into a real
// httpserver.Server with usecase managers on top of a shared pool.
func (e *TestAppServerEnvironment) BuildAppServer() *httpserver.Server {
	pool := manager.NewPool()
	pool.Register(kernel.InstanceID(TestInstanceID), e.Manager)

	dockerManager := usecase.NewDockerManager(pool)
	deployManager := usecase.NewDeployManager(pool)

	return httpserver.SetupServer(otlp_go.OtlpConfig{}, dockerManager, deployManager)
}

// InspectEntity returns a docker InspectResponse with the fields the deploy
// path touches populated, so the usecase mapping does not panic on nil
// sub-structs.
func InspectEntity(id, image string) kernel.ContainerDetailsEntity {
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

// SilenceStdout redirects os.Stdout to io.Discard for the duration of the test
// so the request logging middleware does not spam the test output.
func SilenceStdout(t *testing.T) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, r)
		close(done)
	}()
	t.Cleanup(func() {
		_ = w.Close()
		<-done
		os.Stdout = orig
	})
}

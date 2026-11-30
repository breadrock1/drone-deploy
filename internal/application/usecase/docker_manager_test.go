package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
	"drone-deploy/internal/shared/kernel"

	"github.com/stretchr/testify/mock"
)

func TestDockerManager_GetImages(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetImages", mock.Anything).Return([]kernel.ImageSummary{{Containers: 2}}, nil)

	dm := NewDockerManager(pool)
	images, err := dm.GetImages(context.Background(), "a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(images) != 1 || images[0].Containers != 2 {
		t.Errorf("images = %+v, want single summary with 2 containers", images)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetImages"}) {
		t.Errorf("calls = %v, want [GetImages]", gotCallMethods(m))
	}
}

func TestDockerManager_GetImagesError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetImages", mock.Anything).Return(nil, errBoom)

	dm := NewDockerManager(pool)
	if _, err := dm.GetImages(context.Background(), "a"); err == nil {
		t.Fatal("expected error to propagate from GetImages")
	}
}

func TestDockerManager_AddImage(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, "reg/img:1.0").Return(nil)

	dm := NewDockerManager(pool)
	if err := dm.AddImage(context.Background(), "a", "reg/img:1.0"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"PullImage"}) {
		t.Errorf("calls = %v, want [PullImage]", gotCallMethods(m))
	}
}

func TestDockerManager_AddImageError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDockerManager(pool)
	if err := dm.AddImage(context.Background(), "a", "reg/img:1.0"); err == nil {
		t.Fatal("expected error to propagate from AddImage")
	}
}

func TestDockerManager_GetContainers(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("ListContainers", mock.Anything).Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)

	dm := NewDockerManager(pool)
	containers, err := dm.GetContainers(context.Background(), "a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(containers) != 1 || containers[0].ContainerID != "c1" {
		t.Errorf("containers = %+v, want single c1", containers)
	}
	if !slices.Equal(gotCallMethods(m), []string{"ListContainers"}) {
		t.Errorf("calls = %v, want [ListContainers]", gotCallMethods(m))
	}
}

func TestDockerManager_RestartContainer(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("RestartContainer", mock.Anything, "c1").Return(nil)

	dm := NewDockerManager(pool)
	if err := dm.RestartContainer(context.Background(), "a", "c1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"RestartContainer"}) {
		t.Errorf("calls = %v, want [RestartContainer]", gotCallMethods(m))
	}
}

func TestDockerManager_CloseClient(t *testing.T) {
	// CloseClient больше не является частью DockerManager: жизненным циклом
	// соединений владеет пул (см. manager/pool_test.go TestPool_CloseClosesAll).
}

func TestDockerManager_UnknownInstance(t *testing.T) {
	pool, m := newPool(t, "a")

	dm := NewDockerManager(pool)
	_, err := dm.GetImages(context.Background(), "nope")
	if !errors.Is(err, manager.ErrInstanceNotFound) {
		t.Fatalf("err = %v, want ErrInstanceNotFound", err)
	}
	if len(gotCallMethods(m)) != 0 {
		t.Errorf("manager registered under %q was invoked, want no calls", "a")
	}
}

// TestDockerManager_UnknownInstance_AllMethods ensures every DockerManager
// method surfaces ErrInstanceNotFound from the pool before touching the
// manager, so a typo'd instance id cannot silently target another instance.
func TestDockerManager_UnknownInstance_AllMethods(t *testing.T) {
	tests := []struct {
		name   string
		invoke func(dm *DockerManager, m *mocks.IDeployManager) error
	}{
		{
			name: "GetImages",
			invoke: func(dm *DockerManager, _ *mocks.IDeployManager) error {
				_, err := dm.GetImages(context.Background(), "nope")
				return err
			},
		},
		{
			name: "AddImage",
			invoke: func(dm *DockerManager, m *mocks.IDeployManager) error {
				m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom).Maybe()
				return dm.AddImage(context.Background(), "nope", "img:1")
			},
		},
		{
			name: "GetContainers",
			invoke: func(dm *DockerManager, m *mocks.IDeployManager) error {
				m.On("ListContainers", mock.Anything).Return(nil, errBoom).Maybe()
				_, err := dm.GetContainers(context.Background(), "nope")
				return err
			},
		},
		{
			name: "RestartContainer",
			invoke: func(dm *DockerManager, m *mocks.IDeployManager) error {
				m.On("RestartContainer", mock.Anything, mock.Anything).Return(errBoom).Maybe()
				return dm.RestartContainer(context.Background(), "nope", "c1")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, m := newPool(t, "a")
			dm := NewDockerManager(pool)

			err := tt.invoke(dm, m)
			if !errors.Is(err, manager.ErrInstanceNotFound) {
				t.Fatalf("err = %v, want ErrInstanceNotFound", err)
			}
			if len(gotCallMethods(m)) != 0 {
				t.Errorf("manager registered under %q was invoked (%v), want no calls", "a", gotCallMethods(m))
			}
		})
	}
}

// TestDockerManager_ErrorPropagation covers the errors returned by the
// underlying manager being propagated verbatim by each DockerManager method.
func TestDockerManager_ErrorPropagation(t *testing.T) {
	tests := []struct {
		name    string
		manager func(m *mocks.IDeployManager)
		invoke  func(dm *DockerManager) error
	}{
		{
			name:    "GetImages",
			manager: func(m *mocks.IDeployManager) { m.On("GetImages", mock.Anything).Return(nil, errBoom) },
			invoke:  func(dm *DockerManager) error { _, err := dm.GetImages(context.Background(), "a"); return err },
		},
		{
			name:    "GetContainers",
			manager: func(m *mocks.IDeployManager) { m.On("ListContainers", mock.Anything).Return(nil, errBoom) },
			invoke:  func(dm *DockerManager) error { _, err := dm.GetContainers(context.Background(), "a"); return err },
		},
		{
			name:    "RestartContainer",
			manager: func(m *mocks.IDeployManager) { m.On("RestartContainer", mock.Anything, "c1").Return(errBoom) },
			invoke:  func(dm *DockerManager) error { return dm.RestartContainer(context.Background(), "a", "c1") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, m := newPool(t, "a")
			tt.manager(m)
			dm := NewDockerManager(pool)
			if err := tt.invoke(dm); err == nil {
				t.Fatal("expected the underlying manager error to propagate")
			}
		})
	}
}

func TestDockerManager_SelectsByInstanceID(t *testing.T) {
	mA := mocks.NewIDeployManager(t)
	mB := mocks.NewIDeployManager(t)
	mA.On("GetImages", mock.Anything).Return([]kernel.ImageSummary{{Containers: 1}}, nil).Maybe()
	mB.On("GetImages", mock.Anything).Return([]kernel.ImageSummary{{Containers: 2}}, nil)

	pool := manager.NewPool()
	pool.Register("a", mA)
	pool.Register("b", mB)

	dm := NewDockerManager(pool)
	images, err := dm.GetImages(context.Background(), "b")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(images) != 1 || images[0].Containers != 2 {
		t.Errorf("images = %+v, want the mock registered under %q (2 containers)", images, "b")
	}
	if len(gotCallMethods(mA)) != 0 {
		t.Errorf("calls on %q = %v, want none", "a", gotCallMethods(mA))
	}
	if !slices.Equal(gotCallMethods(mB), []string{"GetImages"}) {
		t.Errorf("calls on %q = %v, want [GetImages]", "b", gotCallMethods(mB))
	}
}

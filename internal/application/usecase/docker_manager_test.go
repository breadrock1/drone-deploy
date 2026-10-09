package usecase

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
	"drone-deploy/internal/shared/kernel"

	"github.com/stretchr/testify/mock"
)

func TestDockerManager_GetImages(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("GetImages", mock.Anything).Return([]kernel.ImageSummary{{Containers: 2}}, nil)

	dm := NewDockerManager(m)
	images, err := dm.GetImages(context.Background())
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
	m := mocks.NewIDeployManager(t)
	m.On("GetImages", mock.Anything).Return(nil, errBoom)

	dm := NewDockerManager(m)
	if _, err := dm.GetImages(context.Background()); err == nil {
		t.Fatal("expected error to propagate from GetImages")
	}
}

func TestDockerManager_AddImage(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, "reg/img:1.0").Return(nil)

	dm := NewDockerManager(m)
	if err := dm.AddImage(context.Background(), "reg/img:1.0"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"PullImage"}) {
		t.Errorf("calls = %v, want [PullImage]", gotCallMethods(m))
	}
}

func TestDockerManager_AddImageError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDockerManager(m)
	if err := dm.AddImage(context.Background(), "reg/img:1.0"); err == nil {
		t.Fatal("expected error to propagate from AddImage")
	}
}

func TestDockerManager_GetContainers(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("ListContainers", mock.Anything).Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)

	dm := NewDockerManager(m)
	containers, err := dm.GetContainers(context.Background())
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
	m := mocks.NewIDeployManager(t)
	m.On("RestartContainer", mock.Anything, "c1").Return(nil)

	dm := NewDockerManager(m)
	if err := dm.RestartContainer(context.Background(), "c1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"RestartContainer"}) {
		t.Errorf("calls = %v, want [RestartContainer]", gotCallMethods(m))
	}
}

func TestDockerManager_CloseClient(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("CloseClient").Return()

	NewDockerManager(m).CloseClient()
	// NewIDeployManager registers AssertExpectations as a t.Cleanup handler,
	// which verifies CloseClient was actually invoked.
}

func TestDockerManager_ReleaseDeploy_Success(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			return inspectEntity(id, "img:old"), nil
		})
	m.On("PullImage", mock.Anything, "img:new").Return(nil)
	m.On("RemoveContainer", mock.Anything, "c1").Return(nil)
	m.On("BuildContainer", mock.Anything, "img:new", mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDockerManager(m)
	err := dm.ReleaseDeploy(context.Background(), manager.DeployParams{
		Project: "p", Service: "web", Container: "app", Image: "img:new",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		"GetContainers", "GetDetails",
		"PullImage", "RemoveContainer", "BuildContainer", "StartContainer", "CheckStatus",
	}
	if !slices.Equal(gotCallMethods(m), want) {
		t.Errorf("calls = %v, want %v", gotCallMethods(m), want)
	}
}

func TestDockerManager_ReleaseDeploy_Rollback(t *testing.T) {
	m := mocks.NewIDeployManager(t)

	// First pull (new image) fails -> release triggers rollback.
	var pullCount int
	m.EXPECT().PullImage(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, _ kernel.ImageTag) error {
			pullCount++
			if pullCount == 1 {
				return errBoom
			}
			return nil
		})

	// Before the failed deploy both containers run the old image; after the
	// partial upgrade c1 is on the new image, c2 stayed on the old one and
	// must be skipped by the rollback filter.
	var detailPass int
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			detailPass++
			if detailPass <= 2 {
				return inspectEntity(id, "img:old"), nil
			}
			if id == "c1" {
				return inspectEntity(id, "img:new"), nil
			}
			return inspectEntity(id, "img:old"), nil
		})
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}, {ContainerID: "c2"}}, nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.EXPECT().BuildContainer(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, tag kernel.ImageTag, _ kernel.ContainerDetails) (kernel.ContainerID, error) {
			return kernel.ContainerID("built-" + tag), nil
		})
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDockerManager(m)
	err := dm.ReleaseDeploy(context.Background(), manager.DeployParams{
		Project: "p", Service: "web", Container: "app", Image: "img:new",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		// GetServiceContainersInfo (both on old image)
		"GetContainers", "GetDetails", "GetDetails",
		// Deploy attempt fails right after pull
		"PullImage",
		// GetServiceContainersInfo for rollback (c1 new, c2 old)
		"GetContainers", "GetDetails", "GetDetails",
		// Rollback redeploys only c1 back to the old image
		"PullImage", "RemoveContainer", "BuildContainer", "StartContainer", "CheckStatus",
	}
	if !slices.Equal(gotCallMethods(m), want) {
		t.Errorf("calls = %v, want %v", gotCallMethods(m), want)
	}
	if pullCount != 2 {
		t.Errorf("pull attempts = %d, want 2 (new image + rollback image)", pullCount)
	}
}

func TestDockerManager_ReleaseDeploy_GetServiceContainersError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").Return(nil, errBoom)

	dm := NewDockerManager(m)
	err := dm.ReleaseDeploy(context.Background(), manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to get service containers") {
		t.Fatalf("err = %v, want wrapping of initial get-containers failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers"}) {
		t.Errorf("calls = %v, want only GetContainers (no rollback on initial failure)", gotCallMethods(m))
	}
}

func TestDockerManager_ReleaseDeploy_RollbackGetContainersError(t *testing.T) {
	m := mocks.NewIDeployManager(t)

	// First lookup succeeds, second (during rollback) fails.
	var getContainersCalls int
	m.EXPECT().GetContainers(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, _ kernel.ServiceName) ([]manager.ContainerInfo, error) {
			getContainersCalls++
			if getContainersCalls == 1 {
				return []manager.ContainerInfo{{ContainerID: "c1"}}, nil
			}
			return nil, errBoom
		})
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			return inspectEntity(id, "img:old"), nil
		})
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDockerManager(m)
	err := dm.ReleaseDeploy(context.Background(), manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to get service containers for rollback") {
		t.Fatalf("err = %v, want wrapping of rollback get-containers failure", err)
	}
}

func TestDockerManager_ReleaseDeploy_RollbackError(t *testing.T) {
	m := mocks.NewIDeployManager(t)

	var pullCount int
	m.EXPECT().PullImage(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, _ kernel.ImageTag) error {
			pullCount++
			if pullCount == 1 {
				return errBoom
			}
			return nil
		})
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)
	// First lookup: container still on the old image. Second lookup (during
	// rollback): the partial deploy already moved it to the new image, so the
	// rollback actually has one container to rebuild — where build fails.
	var detailPass int
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			detailPass++
			if detailPass == 1 {
				return inspectEntity(id, "img:old"), nil
			}
			return inspectEntity(id, "img:new"), nil
		})
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).Return("", errBoom)

	dm := NewDockerManager(m)
	err := dm.ReleaseDeploy(context.Background(), manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to rollback release deploy") {
		t.Fatalf("err = %v, want wrapping of rollback failure", err)
	}
}

func TestDockerManager_ReleaseDeploy_Serialized(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{}, nil)

	// Track the in-flight concurrency of release deploys; the mutex must keep
	// it at 1 even under concurrent /release requests.
	var cur, maxConcurrent int32
	m.EXPECT().PullImage(mock.Anything, mock.Anything).
		RunAndReturn(func(kernel.Ctx, kernel.ImageTag) error {
			n := atomic.AddInt32(&cur, 1)
			for {
				prev := atomic.LoadInt32(&maxConcurrent)
				if n <= prev || atomic.CompareAndSwapInt32(&maxConcurrent, prev, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			atomic.AddInt32(&cur, -1)
			return nil
		})

	dm := NewDockerManager(m)
	par := manager.DeployParams{Service: "web", Image: "img:x"}

	const goroutines = 8
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := dm.ReleaseDeploy(context.Background(), par); err != nil {
				t.Errorf("ReleaseDeploy: %v", err)
			}
		}()
	}
	wg.Wait()

	if got := atomic.LoadInt32(&maxConcurrent); got != 1 {
		t.Errorf("max concurrent release deploys = %d, want 1 (mutex serialization)", got)
	}
	if got := len(gotCallMethods(m)); got != goroutines*2 {
		t.Errorf("recorded calls = %d, want %d (GetContainers + PullImage per release)", got, goroutines*2)
	}
}

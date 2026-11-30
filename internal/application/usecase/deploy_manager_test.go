package usecase

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
	"drone-deploy/internal/shared/kernel"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/mock"
)

// gotCallMethods returns the invoked manager methods in invocation order.
func gotCallMethods(m *mocks.IDeployManager) []string {
	var out []string
	for _, c := range m.Calls {
		out = append(out, c.Method)
	}
	return out
}

func TestDeployManager_GetServiceContainersInfo(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}, {ContainerID: "c2"}}, nil)
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			return inspectEntity(id, "img:old"), nil
		})

	dm := NewDeployManager(pool)
	details, err := dm.GetServiceContainersInfo(context.Background(), "a", manager.DeployParams{Service: "web"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(details) != 2 {
		t.Fatalf("got %d details, want 2", len(details))
	}
	if details[0].Config.Image != "img:old" || details[1].Config.Image != "img:old" {
		t.Errorf("details image = %q and %q, want both %q", details[0].Config.Image, details[1].Config.Image, "img:old")
	}

	want := []string{"GetContainers", "GetDetails", "GetDetails"}
	if !slices.Equal(gotCallMethods(m), want) {
		t.Errorf("calls = %v, want %v", gotCallMethods(m), want)
	}
}

func TestDeployManager_GetServiceContainersInfo_GetContainersError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetContainers", mock.Anything, "web").Return(nil, errBoom)

	dm := NewDeployManager(pool)
	_, err := dm.GetServiceContainersInfo(context.Background(), "a", manager.DeployParams{Service: "web"})
	if err == nil || !containsText(err, "failed to get service containers") {
		t.Fatalf("err = %v, want wrapping of get-containers failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers"}) {
		t.Errorf("calls = %v, want only GetContainers", gotCallMethods(m))
	}
}

func TestDeployManager_GetServiceContainersInfo_GetDetailsError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)
	m.On("GetDetails", mock.Anything, "c1").Return(kernel.ContainerDetailsEntity{}, errBoom)

	dm := NewDeployManager(pool)
	_, err := dm.GetServiceContainersInfo(context.Background(), "a", manager.DeployParams{Service: "web"})
	if err == nil || !containsText(err, "failed to get container details") {
		t.Fatalf("err = %v, want wrapping of get-details failure", err)
	}
}

func TestDeployManager_Deploy(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, "img:new").Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, "img:new", mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{
		inspectEntity("c1", "img:old"),
		inspectEntity("c2", "img:old"),
	}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		"PullImage",
		"RemoveContainer", "BuildContainer", "StartContainer", "CheckStatus",
		"RemoveContainer", "BuildContainer", "StartContainer", "CheckStatus",
	}
	if !slices.Equal(gotCallMethods(m), want) {
		t.Errorf("calls = %v, want %v", gotCallMethods(m), want)
	}
}

func TestDeployManager_Deploy_UnknownInstance(t *testing.T) {
	pool, m := newPool(t, "a")
	dm := NewDeployManager(pool)

	err := dm.Deploy(context.Background(), "nope", manager.DeployParams{Image: "img:new"}, nil)
	if !errors.Is(err, manager.ErrInstanceNotFound) {
		t.Fatalf("err = %v, want ErrInstanceNotFound", err)
	}
	if len(gotCallMethods(m)) != 0 {
		t.Errorf("manager registered under %q was invoked (%v), want no calls", "a", gotCallMethods(m))
	}
}

func TestDeployManager_Deploy_PullImageError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to pull image") {
		t.Fatalf("err = %v, want wrapping of pull failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"PullImage"}) {
		t.Errorf("calls = %v, want only PullImage (stop before touching containers)", gotCallMethods(m))
	}
}

func TestDeployManager_Deploy_RemoveError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, "c1").Return(errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to remove container") {
		t.Fatalf("err = %v, want wrapping of remove failure", err)
	}
}

func TestDeployManager_Deploy_BuildError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).Return("", errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to build container") {
		t.Fatalf("err = %v, want wrapping of build failure", err)
	}
}

func TestDeployManager_Deploy_StartError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to start new container image") {
		t.Fatalf("err = %v, want wrapping of start failure", err)
	}
}

func TestDeployManager_Deploy_CheckStatusError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), "a", manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to check container health") {
		t.Fatalf("err = %v, want wrapping of health-check failure", err)
	}
}

func TestDeployManager_BuildRollbackParams(t *testing.T) {
	pool, _ := newPool(t, "a")
	dm := NewDeployManager(pool)

	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	got := dm.BuildRollbackParams(
		"a",
		manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:new"},
		details,
	)

	want := manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:old"}
	if got != want {
		t.Errorf("rollback params = %+v, want %+v", got, want)
	}
}

func TestDeployManager_Rollback_SkipsContainersAlreadyOnTargetImage(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, "img:old").Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.EXPECT().BuildContainer(mock.Anything, "img:old", mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, tag kernel.ImageTag, _ kernel.ContainerDetails) (kernel.ContainerID, error) {
			return kernel.ContainerID("built-" + tag), nil
		})
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDeployManager(pool)
	// c1 already runs the rollback target image -> must be skipped;
	// c2 runs the failed new image -> must be redeployed onto the old image.
	details := []kernel.ContainerDetailsEntity{
		inspectEntity("c1", "img:old"),
		inspectEntity("c2", "img:new"),
	}
	err := dm.Rollback(context.Background(), "a", manager.DeployParams{Image: "img:old"}, details)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		"PullImage",
		"RemoveContainer", "BuildContainer", "StartContainer", "CheckStatus",
	}
	if !slices.Equal(gotCallMethods(m), want) {
		t.Errorf("calls = %v, want %v (single container rolled back)", gotCallMethods(m), want)
	}
}

func TestDeployManager_Rollback_DeployError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(pool)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:new")}
	err := dm.Rollback(context.Background(), "a", manager.DeployParams{Image: "img:old"}, details)
	if err == nil || !containsText(err, "failed to deploy old image containers") {
		t.Fatalf("err = %v, want wrapping of rollback deploy failure", err)
	}
}

func TestDeployManager_NewDeployManager(t *testing.T) {
	pool := manager.NewPool()
	dm := NewDeployManager(pool)
	if dm.pool != pool {
		t.Error("NewDeployManager does not store the injected pool")
	}
}

func TestDeployManager_ReleaseDeploy_Success(t *testing.T) {
	pool, m := newPool(t, "a")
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

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{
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

func TestDeployManager_ReleaseDeploy_Rollback(t *testing.T) {
	pool, m := newPool(t, "a")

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

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{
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

func TestDeployManager_ReleaseDeploy_GetServiceContainersError(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetContainers", mock.Anything, "web").Return(nil, errBoom)

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to get service containers") {
		t.Fatalf("err = %v, want wrapping of initial get-containers failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers"}) {
		t.Errorf("calls = %v, want only GetContainers (no rollback on initial failure)", gotCallMethods(m))
	}
}

func TestDeployManager_ReleaseDeploy_RollbackGetContainersError(t *testing.T) {
	pool, m := newPool(t, "a")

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

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to get service containers for rollback") {
		t.Fatalf("err = %v, want wrapping of rollback get-containers failure", err)
	}
}

func TestDeployManager_ReleaseDeploy_RollbackError(t *testing.T) {
	pool, m := newPool(t, "a")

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

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to rollback release deploy") {
		t.Fatalf("err = %v, want wrapping of rollback failure", err)
	}
}

func TestDeployManager_UnknownInstance(t *testing.T) {
	pool, m := newPool(t, "a")

	dm := NewDeployManager(pool)
	_, err := dm.GetServiceContainersInfo(context.Background(), "nope", manager.DeployParams{Service: "web"})
	if !errors.Is(err, manager.ErrInstanceNotFound) {
		t.Fatalf("err = %v, want ErrInstanceNotFound", err)
	}
	if len(gotCallMethods(m)) != 0 {
		t.Errorf("manager registered under %q was invoked, want no calls", "a")
	}
}

func TestDeployManager_SelectsByInstanceID(t *testing.T) {
	mA := mocks.NewIDeployManager(t)
	mB := mocks.NewIDeployManager(t)
	mA.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{{ContainerID: "a1"}}, nil).Maybe()
	mA.On("GetDetails", mock.Anything, mock.Anything).Return(kernel.ContainerDetailsEntity{}, nil).Maybe()
	mB.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{{ContainerID: "b1"}}, nil)
	mB.On("GetDetails", mock.Anything, mock.Anything).Return(inspectEntity("b1", "img:old"), nil)

	pool := manager.NewPool()
	pool.Register("a", mA)
	pool.Register("b", mB)

	dm := NewDeployManager(pool)
	details, err := dm.GetServiceContainersInfo(context.Background(), "b", manager.DeployParams{Service: "web"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(details) != 1 || !slices.Equal(gotCallMethods(mB), []string{"GetContainers", "GetDetails"}) {
		t.Errorf("calls on %q = %v, want the pool to select instance b", "b", gotCallMethods(mB))
	}
	if len(gotCallMethods(mA)) != 0 {
		t.Errorf("calls on %q = %v, want none", "a", gotCallMethods(mA))
	}
}

func TestDeployManager_ReleaseDeploy_NoContainers_DeployFails(t *testing.T) {
	pool, m := newPool(t, "a")
	// The service matches zero containers; the image pull still fails. The
	// release must surface the deploy error without panicking on details[0].
	m.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{}, nil)
	m.On("PullImage", mock.Anything, "img:new").Return(errBoom)

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{Service: "web", Image: "img:new"})
	if err == nil || !containsText(err, "failed to pull image") {
		t.Fatalf("err = %v, want the pull failure to surface (no rollback for zero containers)", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers", "PullImage"}) {
		t.Errorf("calls = %v, want [GetContainers PullImage] (no GetDetails, no rollback)", gotCallMethods(m))
	}
}

func TestDeployManager_ReleaseDeploy_NoContainers_Success(t *testing.T) {
	pool, m := newPool(t, "a")
	// No containers matched and the pull succeeds: the release is a no-op that
	// returns nil.
	m.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{}, nil)
	m.On("PullImage", mock.Anything, "img:new").Return(nil)

	dm := NewDeployManager(pool)
	err := dm.ReleaseDeploy(context.Background(), "a", manager.DeployParams{Service: "web", Image: "img:new"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers", "PullImage"}) {
		t.Errorf("calls = %v, want [GetContainers PullImage]", gotCallMethods(m))
	}
}

func TestDeployManager_BuildRollbackParams_EmptyDetails(t *testing.T) {
	pool, _ := newPool(t, "a")
	dm := NewDeployManager(pool)

	got := dm.BuildRollbackParams("a", manager.DeployParams{Project: "p", Service: "web", Image: "img:new"}, nil)
	if got.Image != "img:new" {
		t.Errorf("rollback image = %q, want %q (no-op fallback for empty details)", got.Image, "img:new")
	}
	if got.Project != "p" || got.Service != "web" {
		t.Errorf("rollback params = %+v, want caller project/service preserved", got)
	}
}

func TestDeployManager_BuildRollbackParams_NilConfig(t *testing.T) {
	pool, _ := newPool(t, "a")
	dm := NewDeployManager(pool)

	details := []kernel.ContainerDetailsEntity{
		{ContainerJSONBase: &container.ContainerJSONBase{ID: "c1"}}, // Config is nil
	}

	got := dm.BuildRollbackParams("a", manager.DeployParams{Project: "p", Service: "web", Image: "img:new"}, details)
	if got.Image != "img:new" {
		t.Errorf("rollback image = %q, want %q (no previous image known)", got.Image, "img:new")
	}
}

func TestDeployManager_ReleaseDeploy_Serialized(t *testing.T) {
	pool, m := newPool(t, "a")
	m.On("GetContainers", mock.Anything, "web").Return([]manager.ContainerInfo{}, nil)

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

	dm := NewDeployManager(pool)
	par := manager.DeployParams{Service: "web", Image: "img:x"}

	const goroutines = 8
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := dm.ReleaseDeploy(context.Background(), "a", par); err != nil {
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

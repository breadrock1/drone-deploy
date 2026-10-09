package usecase

import (
	"context"
	"slices"
	"testing"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
	"drone-deploy/internal/shared/kernel"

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
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}, {ContainerID: "c2"}}, nil)
	m.EXPECT().GetDetails(mock.Anything, mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, id kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
			return inspectEntity(id, "img:old"), nil
		})

	dm := NewDeployManager(m)
	details, err := dm.GetServiceContainersInfo(context.Background(), manager.DeployParams{Service: "web"})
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
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").Return(nil, errBoom)

	dm := NewDeployManager(m)
	_, err := dm.GetServiceContainersInfo(context.Background(), manager.DeployParams{Service: "web"})
	if err == nil || !containsText(err, "failed to get service containers") {
		t.Fatalf("err = %v, want wrapping of get-containers failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"GetContainers"}) {
		t.Errorf("calls = %v, want only GetContainers", gotCallMethods(m))
	}
}

func TestDeployManager_GetServiceContainersInfo_GetDetailsError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("GetContainers", mock.Anything, "web").
		Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)
	m.On("GetDetails", mock.Anything, "c1").Return(kernel.ContainerDetailsEntity{}, errBoom)

	dm := NewDeployManager(m)
	_, err := dm.GetServiceContainersInfo(context.Background(), manager.DeployParams{Service: "web"})
	if err == nil || !containsText(err, "failed to get container details") {
		t.Fatalf("err = %v, want wrapping of get-details failure", err)
	}
}

func TestDeployManager_Deploy(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, "img:new").Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, "img:new", mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{
		inspectEntity("c1", "img:old"),
		inspectEntity("c2", "img:old"),
	}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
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

func TestDeployManager_Deploy_PullImageError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to pull image") {
		t.Fatalf("err = %v, want wrapping of pull failure", err)
	}
	if !slices.Equal(gotCallMethods(m), []string{"PullImage"}) {
		t.Errorf("calls = %v, want only PullImage (stop before touching containers)", gotCallMethods(m))
	}
}

func TestDeployManager_Deploy_RemoveError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, "c1").Return(errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to remove container") {
		t.Fatalf("err = %v, want wrapping of remove failure", err)
	}
}

func TestDeployManager_Deploy_BuildError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).Return("", errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to build container") {
		t.Fatalf("err = %v, want wrapping of build failure", err)
	}
}

func TestDeployManager_Deploy_StartError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to start new container image") {
		t.Fatalf("err = %v, want wrapping of start failure", err)
	}
}

func TestDeployManager_Deploy_CheckStatusError(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("BuildContainer", mock.Anything, mock.Anything, mock.Anything).
		Return(kernel.ContainerID("built-img:new"), nil)
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	err := dm.Deploy(context.Background(), manager.DeployParams{Image: "img:new"}, details)
	if err == nil || !containsText(err, "failed to check container health") {
		t.Fatalf("err = %v, want wrapping of health-check failure", err)
	}
}

func TestDeployManager_BuildRollbackParams(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	dm := NewDeployManager(m)

	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:old")}
	got := dm.BuildRollbackParams(
		manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:new"},
		details,
	)

	want := manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:old"}
	if got != want {
		t.Errorf("rollback params = %+v, want %+v", got, want)
	}
}

func TestDeployManager_Rollback_SkipsContainersAlreadyOnTargetImage(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, "img:old").Return(nil)
	m.On("RemoveContainer", mock.Anything, mock.Anything).Return(nil)
	m.EXPECT().BuildContainer(mock.Anything, "img:old", mock.Anything).
		RunAndReturn(func(_ kernel.Ctx, tag kernel.ImageTag, _ kernel.ContainerDetails) (kernel.ContainerID, error) {
			return kernel.ContainerID("built-" + tag), nil
		})
	m.On("StartContainer", mock.Anything, mock.Anything).Return(nil)
	m.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)

	dm := NewDeployManager(m)
	// c1 already runs the rollback target image -> must be skipped;
	// c2 runs the failed new image -> must be redeployed onto the old image.
	details := []kernel.ContainerDetailsEntity{
		inspectEntity("c1", "img:old"),
		inspectEntity("c2", "img:new"),
	}
	err := dm.Rollback(context.Background(), manager.DeployParams{Image: "img:old"}, details)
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
	m := mocks.NewIDeployManager(t)
	m.On("PullImage", mock.Anything, mock.Anything).Return(errBoom)

	dm := NewDeployManager(m)
	details := []kernel.ContainerDetailsEntity{inspectEntity("c1", "img:new")}
	err := dm.Rollback(context.Background(), manager.DeployParams{Image: "img:old"}, details)
	if err == nil || !containsText(err, "failed to deploy old image containers") {
		t.Fatalf("err = %v, want wrapping of rollback deploy failure", err)
	}
}

func TestDeployManager_CloseClient(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	m.On("CloseClient").Return()

	NewDeployManager(m).CloseClient()
	// NewIDeployManager registers AssertExpectations as a t.Cleanup handler,
	// which verifies CloseClient was actually invoked.
}

func TestDeployManager_NewDeployManager(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	dm := NewDeployManager(m)
	if dm.Manager != manager.IDeployManager(m) {
		t.Error("NewDeployManager does not store the injected manager")
	}
}

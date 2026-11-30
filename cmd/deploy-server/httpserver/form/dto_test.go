package form

import (
	"testing"

	"drone-deploy/internal/application/services/manager"

	"github.com/docker/docker/api/types/image"
)

func TestDeployForm_ToDeployParams(t *testing.T) {
	f := DeployForm{Project: "p", Service: "web", Container: "app", Image: "img:1"}
	got := f.ToDeployParams()
	want := manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:1"}
	if got != want {
		t.Errorf("ToDeployParams() = %+v, want %+v", got, want)
	}
}

func TestDeployForm_ToDeployParams_Empty(t *testing.T) {
	var f DeployForm // pointer receiver requires an addressable form
	got := f.ToDeployParams()
	if got != (manager.DeployParams{}) {
		t.Errorf("ToDeployParams() for empty form = %+v, want zero params", got)
	}
}

func TestImageFromSummary(t *testing.T) {
	s := image.Summary{
		ID:         "sha256:abc",
		RepoTags:   []string{"reg/app:1.0", "reg/app:latest"},
		Size:       1024,
		Created:    1700000000,
		Containers: 2,
	}
	got := ImageFromSummary(s)

	if got.ID != "sha256:abc" || got.Size != 1024 || got.Created != 1700000000 || got.Containers != 2 {
		t.Errorf("scalar fields = %+v", got)
	}
	if got.RepoTags == nil || len(got.RepoTags) != 2 || got.RepoTags[0] != "reg/app:1.0" {
		t.Errorf("RepoTags = %v, want [reg/app:1.0 reg/app:latest]", got.RepoTags)
	}
}

func TestContainerFromInfo(t *testing.T) {
	ci := manager.ContainerInfo{
		ContainerID:   "c1",
		ContainerName: "/web",
		ImageID:       "sha256:def",
		ImageTag:      "reg/web:1.0",
	}
	got := ContainerFromInfo(ci)
	want := ContainerSchema{
		ContainerID:   "c1",
		ContainerName: "/web",
		ImageID:       "sha256:def",
		ImageTag:      "reg/web:1.0",
	}
	if got != want {
		t.Errorf("ContainerFromInfo() = %+v, want %+v", got, want)
	}
}

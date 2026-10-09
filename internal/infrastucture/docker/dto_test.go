package docker

import (
	"testing"

	"drone-deploy/internal/application/services/manager"

	"github.com/docker/docker/api/types/container"
)

func TestIntoContainerInfo(t *testing.T) {
	summaries := []container.Summary{
		{
			ID:      "c1",
			Names:   []string{"/web", "/web_2"},
			Image:   "reg/web:1.0",
			ImageID: "sha256:abc",
		},
		{
			ID:      "c2",
			Names:   []string{"/worker"},
			Image:   "reg/worker:2.0",
			ImageID: "sha256:def",
		},
	}

	got := IntoContainerInfo(summaries)
	want := []manager.ContainerInfo{
		{ContainerID: "c1", ContainerName: "/web", ImageID: "sha256:abc", ImageTag: "reg/web:1.0"},
		{ContainerID: "c2", ContainerName: "/worker", ImageID: "sha256:def", ImageTag: "reg/worker:2.0"},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestIntoContainerInfo_Empty(t *testing.T) {
	if got := IntoContainerInfo(nil); got == nil || len(got) != 0 {
		t.Errorf("IntoContainerInfo(nil) = %v, want empty non-nil slice", got)
	}
}

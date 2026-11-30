package kernel

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
)

func TestFromContainerInspect(t *testing.T) {
	inspect := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:    "abc123",
			Name:  "/web",
			Image: "reg/web:1.0",
			HostConfig: &container.HostConfig{
				NetworkMode: "compose_default",
			},
			State: &container.State{Status: "running"},
		},
		Mounts: []container.MountPoint{
			{Type: "volume", Source: "vol-web", Destination: "/data", RW: true},
			{Type: "bind", Source: "/host/path", Destination: "/app", RW: false},
		},
		Config: &container.Config{
			Image:      "reg/web:1.0",
			Cmd:        []string{"server", "--port=80"},
			Entrypoint: []string{"/bin/app"},
			Env:        []string{"FOO=1", "BAR=2"},
			Labels:     map[string]string{"com.docker.compose.service": "web"},
		},
		NetworkSettings: &container.NetworkSettings{
			NetworkSettingsBase: container.NetworkSettingsBase{
				Ports: nat.PortMap{
					"8080/tcp": []nat.PortBinding{{HostIP: "0.0.0.0", HostPort: "8080"}},
				},
			},
			Networks: map[string]*network.EndpointSettings{
				"compose_default": {NetworkID: "net-1"},
			},
		},
	}

	got := FromContainerInspect(inspect)

	if got.ContainerID != "abc123" {
		t.Errorf("ContainerID = %q, want %q", got.ContainerID, "abc123")
	}
	if got.ContainerName != "/web" {
		t.Errorf("ContainerName = %q, want %q", got.ContainerName, "/web")
	}
	if got.ImageTag != "reg/web:1.0" {
		t.Errorf("ImageTag = %q, want %q", got.ImageTag, "reg/web:1.0")
	}
	if got.Status != "running" {
		t.Errorf("Status = %q, want %q", got.Status, "running")
	}
	if got.NetworkMode != "compose_default" {
		t.Errorf("NetworkMode = %q, want %q", got.NetworkMode, "compose_default")
	}
	if len(got.Command) != 2 || got.Command[0] != "server" {
		t.Errorf("Command = %v, want [server --port=80]", got.Command)
	}
	if len(got.Entrypoint) != 1 || got.Entrypoint[0] != "/bin/app" {
		t.Errorf("Entrypoint = %v, want [/bin/app]", got.Entrypoint)
	}
	if len(got.EnvVars) != 2 || got.EnvVars[0] != "FOO=1" {
		t.Errorf("EnvVars = %v, want [FOO=1 BAR=2]", got.EnvVars)
	}
	if got.Labels["com.docker.compose.service"] != "web" {
		t.Errorf("Labels = %v, want service=web", got.Labels)
	}
	if got.Networks["compose_default"] == nil || got.Networks["compose_default"].NetworkID != "net-1" {
		t.Errorf("Networks = %+v, want compose_default/net-1", got.Networks)
	}
	if got.PortBindings["8080/tcp"] == nil || got.PortBindings["8080/tcp"][0].HostPort != "8080" {
		t.Errorf("PortBindings = %+v, want 8080->8080", got.PortBindings)
	}

	// Mounts: destination is Target, and ReadOnly is the inverse of RW.
	if len(got.Mounts) != 2 {
		t.Fatalf("Mounts len = %d, want 2", len(got.Mounts))
	}
	rw := got.Mounts[0]
	if rw.Type != "volume" || rw.Source != "vol-web" || rw.Target != "/data" {
		t.Errorf("rw mount = %+v, want volume vol-web:/data", rw)
	}
	if rw.ReadOnly {
		t.Error("ReadOnly = true for a RW mount, want false")
	}
	ro := got.Mounts[1]
	if ro.Type != "bind" || ro.Source != "/host/path" || ro.Target != "/app" {
		t.Errorf("ro mount = %+v, want bind /host/path:/app", ro)
	}
	if !ro.ReadOnly {
		t.Error("ReadOnly = false for a RO mount, want true")
	}
}

func TestFromContainerInspect_NoMounts(t *testing.T) {
	got := FromContainerInspect(container.InspectResponse{})
	if got.Mounts == nil {
		t.Error("Mounts = nil, want non-nil empty slice")
	}
	if len(got.Mounts) != 0 {
		t.Errorf("Mounts len = %d, want 0", len(got.Mounts))
	}
}

func TestFromContainerInspect_PartialFields(t *testing.T) {
	inspect := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{ID: "id", Name: "/name"},
		Config:            &container.Config{},
	}
	got := FromContainerInspect(inspect)

	if got.ContainerID != "id" || got.ContainerName != "/name" {
		t.Errorf("got %q/%q, want id//name", got.ContainerID, got.ContainerName)
	}
	if got.ImageTag != "" {
		t.Errorf("ImageTag = %q, want empty", got.ImageTag)
	}
}

package bootstrap

import (
	"strings"
	"testing"
	"time"

	"drone-deploy/cmd/config"
	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/infrastucture/docker"
)

func TestBuildDockerPool(t *testing.T) {
	cfg := config.DockerConfig{
		Instances: []config.InstanceConfig{
			{ID: "main", Config: docker.Config{Host: "http://127.0.0.1:0", Timeout: time.Second}},
			{ID: "worker", Config: docker.Config{Host: "unix:///tmp/nonexistent-docker.sock", Timeout: time.Second}},
		},
	}

	pool, err := BuildDockerPool(cfg)
	if err != nil {
		t.Fatalf("BuildDockerPool: %v", err)
	}

	for _, id := range []string{"main", "worker"} {
		m, err := pool.Get(id)
		if err != nil {
			t.Fatalf("%q not registered: %v", id, err)
		}
		if m == nil {
			t.Errorf("%q registered a nil manager", id)
		}
	}
}

func TestBuildDockerPool_EmptyInstances(t *testing.T) {
	pool, err := BuildDockerPool(config.DockerConfig{})
	if err != nil {
		t.Fatalf("BuildDockerPool: %v", err)
	}
	if _, err := pool.Get("nope"); err == nil {
		t.Fatal("expected an error for an unknown instance in an empty pool")
	} else if w := (manager.ErrInstanceNotFound); !strings.Contains(err.Error(), w.Error()) {
		t.Errorf("err = %v, want ErrInstanceNotFound", err)
	}
}

func TestBuildDockerPool_CreateClientError(t *testing.T) {
	cfg := config.DockerConfig{
		Instances: []config.InstanceConfig{
			// No scheme separator — ParseHostURL fails and CreateClient errors.
			{ID: "bad", Config: docker.Config{Host: "malformed-host"}},
		},
	}

	_, err := BuildDockerPool(cfg)
	if err == nil {
		t.Fatal("expected an error for an unresolvable docker host")
	}
	if !strings.Contains(err.Error(), `docker instance "bad"`) {
		t.Errorf("err = %v, want it to mention the failing instance id", err)
	}
}

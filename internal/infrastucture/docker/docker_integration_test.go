package docker

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"drone-deploy/internal/shared/kernel"
)

// Integration tests for the docker adapter. They talk to a real Docker daemon
// and are skipped at runtime when none is reachable, so `go test ./...` stays
// green in CI without a daemon.

const (
	// pullableImage is pulled anonymously via the adapter's PullImage path.
	pullableImage = "alpine:3.20"
	// testTimeout bounds the daemon calls made by these tests.
	testTimeout = 10 * time.Second
)

// probeCandidates lists daemon hosts to try in order: the standard env
// override, the well-known unix socket and the Colima default socket.
var probeCandidates = []string{
	os.Getenv("DOCKER_HOST"),
	"unix:///var/run/docker.sock",
	"unix:///Users/gleakimov/.colima/default/docker.sock",
}

var (
	testHostOnce sync.Once
	testHost     string
)

// resolveTestHost probes each candidate daemon host once and caches the first
// reachable one (or the empty string).
func resolveTestHost() string {
	testHostOnce.Do(func() {
		for _, host := range probeCandidates {
			if host == "" {
				continue
			}
			cli, err := CreateClient(Config{Host: host, Timeout: 2 * time.Second})
			if err != nil {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, pingErr := cli.client.Ping(ctx)
			cancel()
			cli.CloseClient()
			if pingErr == nil {
				testHost = host
				return
			}
		}
	})
	return testHost
}

// requireTestClient returns a Client bound to a reachable daemon, or skips the
// test when no daemon is available.
func requireTestClient(t *testing.T) *Client {
	t.Helper()
	host := resolveTestHost()
	if host == "" {
		t.Skip("docker daemon is not reachable; skipping docker integration test")
	}

	cli, err := CreateClient(Config{Host: host, Timeout: testTimeout})
	if err != nil {
		t.Fatalf("CreateClient(%q): %v", host, err)
	}
	return cli
}

// imageExists reports whether the given tag resolves to a local image.
func (c *Client) imageExists(ctx kernel.Ctx, tag string) bool {
	_, err := c.client.ImageInspect(ctx, tag)
	return err == nil
}

// ensureTestImage returns a tag that is present or can be pulled anonymously;
// it exercises the adapter's PullImage path and skips when no image is
// usable at all.
func ensureTestImage(t *testing.T, cli *Client) string {
	t.Helper()
	ctx := context.Background()

	for _, tag := range []string{pullableImage, "alpine:latest", "debian:bookworm-slim"} {
		if cli.imageExists(ctx, tag) {
			return tag
		}
	}

	if err := cli.PullImage(ctx, pullableImage); err == nil {
		return pullableImage
	}

	for _, tag := range []string{"alpine:latest", "debian:bookworm-slim"} {
		if cli.imageExists(ctx, tag) {
			return tag
		}
	}

	t.Skipf("no usable image: anonymous pull of %q failed and no local fallback present", pullableImage)
	return ""
}

// uniqueContainerName returns a docker-valid, collision-resistant name.
func uniqueContainerName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// removeTestContainer best-effort cleanup used from defers.
func removeTestContainer(cli *Client, id kernel.ContainerID) {
	_ = cli.RemoveContainer(context.Background(), id)
}

func TestIntegration_GetImages(t *testing.T) {
	cli := requireTestClient(t)
	tag := ensureTestImage(t, cli)

	images, err := cli.GetImages(context.Background())
	if err != nil {
		t.Fatalf("GetImages: %v", err)
	}
	if len(images) == 0 {
		t.Fatal("GetImages returned an empty list while the daemon has images")
	}

	for _, img := range images {
		if slices.Contains(img.RepoTags, tag) {
			return
		}
	}
	t.Errorf("GetImages result does not contain %q (got %d images)", tag, len(images))
}

func TestIntegration_PullImage(t *testing.T) {
	cli := requireTestClient(t)
	ctx := context.Background()

	if cli.imageExists(ctx, pullableImage) {
		t.Logf("%s already present, skipping pull", pullableImage)
		return
	}

	err := cli.PullImage(ctx, pullableImage)
	if err != nil {
		t.Skipf("registry unreachable for anonymous pull: %v", err)
	}
	if !cli.imageExists(ctx, pullableImage) {
		t.Errorf("%s not present after a successful pull", pullableImage)
	}
}

func TestIntegration_ListContainersAndGetDetails(t *testing.T) {
	cli := requireTestClient(t)
	tag := ensureTestImage(t, cli)
	ctx := context.Background()

	name := uniqueContainerName("dc-itest-list")
	settings := kernel.ContainerDetails{
		ContainerName: name,
		Command:       []string{"sleep", "infinity"},
		Labels:        map[string]string{"drone-deploy-itest": "list"},
		NetworkMode:   "bridge",
	}

	id, err := cli.BuildContainer(ctx, tag, settings)
	if err != nil {
		t.Fatalf("BuildContainer: %v", err)
	}
	defer removeTestContainer(cli, id)

	list, err := cli.ListContainers(ctx)
	if err != nil {
		t.Fatalf("ListContainers: %v", err)
	}

	found := false
	for _, info := range list {
		if info.ContainerID == id && info.ContainerName == "/"+name {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("container %s (%s) not found via ListContainers; listing had %d entries", id, name, len(list))
	}

	details, err := cli.GetDetails(ctx, id)
	if err != nil {
		t.Fatalf("GetDetails: %v", err)
	}
	if details.Config == nil || details.Config.Image != tag {
		t.Errorf("details.Config.Image = %v, want %q", details.Config, tag)
	}
}

func TestIntegration_ContainerLifecycle(t *testing.T) {
	cli := requireTestClient(t)
	tag := ensureTestImage(t, cli)
	ctx := context.Background()

	name := uniqueContainerName("dc-itest-lifecycle")
	settings := kernel.ContainerDetails{
		ContainerName: name,
		Command:       []string{"sleep", "infinity"},
		EnvVars:       []string{"DRONE_DEPLOY_ITEST=1"},
		Labels:        map[string]string{"drone-deploy-itest": "lifecycle"},
		NetworkMode:   "bridge",
	}

	id, err := cli.BuildContainer(ctx, tag, settings)
	if err != nil {
		t.Fatalf("BuildContainer: %v", err)
	}
	defer removeTestContainer(cli, id)
	if id == "" {
		t.Fatal("BuildContainer returned an empty container ID")
	}

	if err := cli.StartContainer(ctx, id); err != nil {
		t.Fatalf("StartContainer: %v", err)
	}
	defer func() {
		_ = cli.StopContainer(context.Background(), id)
	}()

	details, err := cli.GetDetails(ctx, id)
	if err != nil {
		t.Fatalf("GetDetails after start: %v", err)
	}
	if details.State == nil || details.State.Status != "running" {
		t.Fatalf("container state = %v, want running", details.State)
	}

	if err := cli.CheckStatus(ctx, id); err != nil {
		t.Fatalf("CheckStatus on running container: %v", err)
	}

	if err := cli.RestartContainer(ctx, id); err != nil {
		t.Fatalf("RestartContainer: %v", err)
	}
	details, err = cli.GetDetails(ctx, id)
	if err != nil {
		t.Fatalf("GetDetails after restart: %v", err)
	}
	if details.State == nil || details.State.Status != "running" {
		t.Fatalf("container state after restart = %v, want running", details.State)
	}

	if err := cli.StopContainer(ctx, id); err != nil {
		t.Fatalf("StopContainer: %v", err)
	}
	details, err = cli.GetDetails(ctx, id)
	if err != nil {
		t.Fatalf("GetDetails after stop: %v", err)
	}
	if details.State == nil {
		t.Fatal("container state is nil after stop")
	}
	if details.State.Status != "exited" && details.State.Status != "created" {
		t.Fatalf("container state after stop = %q, want exited/created", details.State.Status)
	}

	if err := cli.RemoveContainer(ctx, id); err != nil {
		t.Fatalf("RemoveContainer: %v", err)
	}
	if _, err := cli.GetDetails(ctx, id); err == nil {
		t.Error("GetDetails succeeded for a removed container, want error")
	}
}

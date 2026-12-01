package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"drone-deploy/internal/shared/kernel"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

// fakeDocker is a minimal in-process Docker Engine API server used to unit-test
// the adapter without a real daemon. Requests are matched by "METHOD /path"
// (the leading /vX.Y API-version prefix is stripped) and every hit is counted.
type fakeDocker struct {
	t   *testing.T
	mu  sync.Mutex
	mux map[string]http.HandlerFunc
	n   map[string]int
}

func newFakeDocker(t *testing.T) *fakeDocker {
	return &fakeDocker{
		t:   t,
		mux: make(map[string]http.HandlerFunc),
		n:   make(map[string]int),
	}
}

var apiVersionPrefixRe = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)

func (f *fakeDocker) routeKey(r *http.Request) string {
	return r.Method + " " + apiVersionPrefixRe.ReplaceAllString(r.URL.Path, "")
}

// Handle registers a handler for "METHOD /path".
func (f *fakeDocker) Handle(method, path string, h http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mux[method+" "+path] = h
}

func (f *fakeDocker) Calls(method, path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n[method+" "+path]
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := f.routeKey(r)
	f.mu.Lock()
	h, ok := f.mux[key]
	if ok {
		f.n[key]++
	}
	f.mu.Unlock()
	if !ok {
		http.Error(w, fmt.Sprintf("unexpected route %s", key), http.StatusNotFound)
		return
	}
	h(w, r)
}

func (f *fakeDocker) Server() *httptest.Server {
	return httptest.NewServer(f)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		panic(err)
	}
}

// writePullStream writes docker pull progress messages as NDJSON.
func writePullStream(w http.ResponseWriter, msgs ...any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	for _, m := range msgs {
		if err := enc.Encode(m); err != nil {
			return
		}
	}
}

func testConfig() Config {
	return Config{
		Timeout: 5 * time.Second,
		HealthCheck: HealthCheckConfig{
			StartRetry: 2,
			RetryDelay: 0,
		},
	}
}

// newClientFor builds an adapter Client whose SDK client speaks to the fake
// server with a fixed API version (no /_ping negotiation needed).
func newClientFor(t *testing.T, srv *httptest.Server, cfg Config) *Client {
	t.Helper()
	cli, err := client.NewClientWithOpts(
		client.WithHost(srv.URL),
		client.WithVersion("1.47"),
		client.WithTimeout(5*time.Second),
	)
	if err != nil {
		t.Fatalf("NewClientWithOpts: %v", err)
	}
	c := &Client{config: cfg, client: cli}
	t.Cleanup(c.CloseClient)
	return c
}

func TestCreateClient_Success(t *testing.T) {
	c, err := CreateClient(Config{Host: "http://127.0.0.1:0", Timeout: time.Second})
	if err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	c.CloseClient()
}

func TestCreateClient_InvalidHost(t *testing.T) {
	_, err := CreateClient(Config{Host: "malformed-host"})
	if err == nil || !strings.Contains(err.Error(), "failed to create docker client") {
		t.Fatalf("err = %v, want wrapped client creation failure", err)
	}
}

func TestCloseClient_NilClient(t *testing.T) {
	c := &Client{}
	c.CloseClient() // must not panic
}

func TestClient_GetImages(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/images/json", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") != "1" {
			t.Errorf("all query = %q, want 1", r.URL.Query().Get("all"))
		}
		writeJSON(w, []image.Summary{
			{ID: "sha256:1", RepoTags: []string{"reg/app:1.0"}, Size: 5, Created: 123, Containers: 2},
		})
	})

	c := newClientFor(t, f.Server(), testConfig())
	images, err := c.GetImages(context.Background())
	if err != nil {
		t.Fatalf("GetImages: %v", err)
	}
	if len(images) != 1 || images[0].ID != "sha256:1" || images[0].Containers != 2 {
		t.Errorf("images = %+v, want single summary", images)
	}
	if f.Calls("GET", "/images/json") != 1 {
		t.Errorf("route hits = %d, want 1", f.Calls("GET", "/images/json"))
	}
}

func TestClient_GetImages_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/images/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	_, err := c.GetImages(context.Background())
	if err == nil || !strings.Contains(err.Error(), "failed to load images list") {
		t.Fatalf("err = %v, want wrapping of list failure", err)
	}
}

func TestClient_ListContainers(t *testing.T) {
	f := newFakeDocker(t)
	expected := []container.Summary{
		{ID: "c1", Names: []string{"/web", "/web_2"}, Image: "reg/web:1.0", ImageID: "sha256:abc"},
		{ID: "c2", Names: []string{"/worker"}, Image: "reg/worker:2.0", ImageID: "sha256:def"},
	}
	f.Handle("GET", "/containers/json", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") != "1" {
			t.Errorf("all query = %q, want 1", r.URL.Query().Get("all"))
		}
		writeJSON(w, expected)
	})

	c := newClientFor(t, f.Server(), testConfig())
	got, err := c.ListContainers(context.Background())
	if err != nil {
		t.Fatalf("ListContainers: %v", err)
	}
	if len(got) != 2 || got[0].ContainerID != "c1" || got[0].ContainerName != "/web" || got[1].ImageTag != "reg/worker:2.0" {
		t.Errorf("got = %+v, want containers mapped via IntoContainerInfo", got)
	}
}

func TestClient_ListContainers_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	_, err := c.ListContainers(context.Background())
	if err == nil || !strings.Contains(err.Error(), "failed to load containers list") {
		t.Fatalf("err = %v, want wrapping of list failure", err)
	}
}

func TestClient_GetContainers_FiltersByLabel(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/json", func(w http.ResponseWriter, r *http.Request) {
		filters := r.URL.Query().Get("filters")
		if !strings.Contains(filters, "com.docker.compose.service") || !strings.Contains(filters, "web") {
			t.Errorf("filters = %q, want label com.docker.compose.service=web", filters)
		}
		writeJSON(w, []container.Summary{{ID: "c1", Names: []string{"/web"}, Image: "reg/web:1.0"}})
	})

	c := newClientFor(t, f.Server(), testConfig())
	got, err := c.GetContainers(context.Background(), "web")
	if err != nil {
		t.Fatalf("GetContainers: %v", err)
	}
	if len(got) != 1 || got[0].ContainerID != "c1" {
		t.Errorf("got = %+v, want single web container", got)
	}
}

func TestClient_GetContainers_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	_, err := c.GetContainers(context.Background(), "web")
	if err == nil || !strings.Contains(err.Error(), "failed to load containers list") {
		t.Fatalf("err = %v, want wrapping of list failure", err)
	}
}

func TestClient_GetDetails(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/c1/json", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, container.InspectResponse{
			ContainerJSONBase: &container.ContainerJSONBase{ID: "c1", Image: "reg/web:1.0"},
			Config:            &container.Config{Image: "reg/web:1.0"},
			NetworkSettings:   &container.NetworkSettings{},
		})
	})

	c := newClientFor(t, f.Server(), testConfig())
	details, err := c.GetDetails(context.Background(), "c1")
	if err != nil {
		t.Fatalf("GetDetails: %v", err)
	}
	if details.ContainerJSONBase == nil || details.ContainerJSONBase.ID != "c1" {
		t.Errorf("details = %+v, want container c1", details.ContainerJSONBase)
	}
	if details.Config == nil || details.Config.Image != "reg/web:1.0" {
		t.Errorf("details.Config = %+v, want image reg/web:1.0", details.Config)
	}
}

func TestClient_GetDetails_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/c1/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no such container", http.StatusNotFound)
	})

	c := newClientFor(t, f.Server(), testConfig())
	_, err := c.GetDetails(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to inspect container") {
		t.Fatalf("err = %v, want wrapping of inspect failure", err)
	}
}

func TestClient_StopContainer_PassesTimeoutInSeconds(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/stop", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("t"); got != "30" {
			t.Errorf("t query = %q, want 30 (the configured timeout in seconds)", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	cfg := testConfig()
	cfg.Timeout = 30 * time.Second
	c := newClientFor(t, f.Server(), cfg)
	if err := c.StopContainer(context.Background(), "c1"); err != nil {
		t.Fatalf("StopContainer: %v", err)
	}
	if f.Calls("POST", "/containers/c1/stop") != 1 {
		t.Errorf("route hits = %d, want 1", f.Calls("POST", "/containers/c1/stop"))
	}
}

func TestClient_StopContainer_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/stop", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.StopContainer(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to stop container") {
		t.Fatalf("err = %v, want wrapping of stop failure", err)
	}
}

func TestClient_RemoveContainer_Forces(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("DELETE", "/containers/c1", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("force") != "1" {
			t.Errorf("force query = %q, want 1", r.URL.Query().Get("force"))
		}
		w.WriteHeader(http.StatusNoContent)
	})

	c := newClientFor(t, f.Server(), testConfig())
	if err := c.RemoveContainer(context.Background(), "c1"); err != nil {
		t.Fatalf("RemoveContainer: %v", err)
	}
}

func TestClient_RemoveContainer_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("DELETE", "/containers/c1", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.RemoveContainer(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to remove container") {
		t.Fatalf("err = %v, want wrapping of remove failure", err)
	}
}

func TestClient_RestartContainer(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/restart", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	c := newClientFor(t, f.Server(), testConfig())
	if err := c.RestartContainer(context.Background(), "c1"); err != nil {
		t.Fatalf("RestartContainer: %v", err)
	}
}

func TestClient_RestartContainer_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/restart", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.RestartContainer(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to restart container") {
		t.Fatalf("err = %v, want wrapping of restart failure", err)
	}
}

func TestClient_StartContainer(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/start", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	c := newClientFor(t, f.Server(), testConfig())
	if err := c.StartContainer(context.Background(), "c1"); err != nil {
		t.Fatalf("StartContainer: %v", err)
	}
}

func TestClient_StartContainer_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/c1/start", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.StartContainer(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to start container") {
		t.Fatalf("err = %v, want wrapping of start failure", err)
	}
}

func TestClient_BuildContainer(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/create", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("name"); got != "web" {
			t.Errorf("name query = %q, want web", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		if !strings.Contains(string(body), `"Image":"reg/app:1.0"`) {
			t.Errorf("body does not set the new image: %s", body)
		}
		if !strings.Contains(string(body), `"Name":"unless-stopped"`) {
			t.Errorf("body does not set the unless-stopped restart policy: %s", body)
		}
		writeJSON(w, container.CreateResponse{ID: "built-1"})
	})

	c := newClientFor(t, f.Server(), testConfig())
	settings := kernel.ContainerDetails{
		ContainerName: "web",
		Command:       []string{"/bin/sh"},
		EnvVars:       []string{"FOO=1"},
		Labels:        map[string]string{"com.docker.compose.service": "web"},
		NetworkMode:   "bridge",
	}
	id, err := c.BuildContainer(context.Background(), "reg/app:1.0", settings)
	if err != nil {
		t.Fatalf("BuildContainer: %v", err)
	}
	if id != "built-1" {
		t.Errorf("built ID = %q, want built-1", id)
	}
}

func TestClient_BuildContainer_Error(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/containers/create", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	_, err := c.BuildContainer(context.Background(), "reg/app:1.0", kernel.ContainerDetails{})
	if err == nil || !strings.Contains(err.Error(), "failed to create container") {
		t.Fatalf("err = %v, want wrapping of create failure", err)
	}
}

func TestClient_PullImage_Success(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/images/create", func(w http.ResponseWriter, r *http.Request) {
		// The SDK normalizes the reference and prepends the docker.io registry.
		if got := r.URL.Query().Get("fromImage"); got != "docker.io/reg/app" {
			t.Errorf("fromImage = %q, want docker.io/reg/app", got)
		}
		writePullStream(w,
			map[string]string{"status": "Pulling from reg/app"},
			map[string]string{"status": "Download complete"},
			map[string]string{"status": "Status: Downloaded newer image"},
		)
	})

	c := newClientFor(t, f.Server(), testConfig())
	if err := c.PullImage(context.Background(), "reg/app:1.0"); err != nil {
		t.Fatalf("PullImage: %v", err)
	}
	if f.Calls("POST", "/images/create") != 1 {
		t.Errorf("route hits = %d, want 1", f.Calls("POST", "/images/create"))
	}
}

func TestClient_PullImage_ErrorInStream(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/images/create", func(w http.ResponseWriter, _ *http.Request) {
		writePullStream(w,
			map[string]string{"status": "Pulling from reg/app"},
			map[string]string{"error": "manifest unknown"},
		)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.PullImage(context.Background(), "reg/app:1.0")
	if err == nil {
		t.Fatal("expected the pull to fail on a stream error message")
	}
	if !strings.Contains(err.Error(), "manifest unknown") {
		t.Errorf("err = %v, want the daemon's error message to be surfaced", err)
	}
}

func TestClient_PullImage_ErrorDetailInStream(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/images/create", func(w http.ResponseWriter, _ *http.Request) {
		writePullStream(w, map[string]any{
			"errorDetail": map[string]any{"message": "pull access denied"},
		})
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.PullImage(context.Background(), "reg/app:1.0")
	if err == nil || !strings.Contains(err.Error(), "pull access denied") {
		t.Fatalf("err = %v, want the errorDetail message to be surfaced", err)
	}
}

func TestClient_PullImage_DecodeError(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/images/create", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"Pulling"}` + "\n" + `this is not json`))
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.PullImage(context.Background(), "reg/app:1.0")
	if err == nil || !strings.Contains(err.Error(), "failed to decode image pull response") {
		t.Fatalf("err = %v, want wrapping of the decode failure", err)
	}
}

func TestClient_PullImage_HTTPError(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("POST", "/images/create", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})

	c := newClientFor(t, f.Server(), testConfig())
	err := c.PullImage(context.Background(), "reg/app:1.0")
	if err == nil || !strings.Contains(err.Error(), "failed to pull image") {
		t.Fatalf("err = %v, want wrapping of the pull failure", err)
	}
}

// checkStatusServer returns a fake server whose /containers/{id}/json handler
// reports the given state, advancing one step per call.
func checkStatusServer(t *testing.T, states ...string) *fakeDocker {
	t.Helper()
	f := newFakeDocker(t)
	idx := 0
	f.Handle("GET", "/containers/c1/json", func(w http.ResponseWriter, _ *http.Request) {
		state := states[idx]
		if idx < len(states)-1 {
			idx++
		}
		writeJSON(w, container.InspectResponse{
			ContainerJSONBase: &container.ContainerJSONBase{State: &container.State{Status: state}},
		})
	})
	return f
}

func TestClient_CheckStatus_Running(t *testing.T) {
	f := checkStatusServer(t, "running")
	c := newClientFor(t, f.Server(), testConfig())

	if err := c.CheckStatus(context.Background(), "c1"); err != nil {
		t.Fatalf("CheckStatus on running container: %v", err)
	}
	if got := f.Calls("GET", "/containers/c1/json"); got != 1 {
		t.Errorf("inspect hits = %d, want 1 (no retries when healthy)", got)
	}
}

func TestClient_CheckStatus_RecoversAfterRetries(t *testing.T) {
	f := checkStatusServer(t, "exited", "running")
	c := newClientFor(t, f.Server(), testConfig())

	if err := c.CheckStatus(context.Background(), "c1"); err != nil {
		t.Fatalf("CheckStatus after recovery: %v", err)
	}
	if got := f.Calls("GET", "/containers/c1/json"); got != 2 {
		t.Errorf("inspect hits = %d, want 2 (exited then running)", got)
	}
}

func TestClient_CheckStatus_AlwaysFailed(t *testing.T) {
	f := checkStatusServer(t, "exited", "exited")
	c := newClientFor(t, f.Server(), testConfig())

	err := c.CheckStatus(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "is exited") {
		t.Fatalf("err = %v, want the exited status surfaced", err)
	}
	if got := f.Calls("GET", "/containers/c1/json"); got != 2 {
		t.Errorf("inspect hits = %d, want 2 (one per configured retry)", got)
	}
}

func TestClient_CheckStatus_RestartingIsFailure(t *testing.T) {
	f := checkStatusServer(t, "restarting", "restarting")
	c := newClientFor(t, f.Server(), testConfig())

	err := c.CheckStatus(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "is exited") {
		t.Fatalf("err = %v, want restarting treated as a failure", err)
	}
}

func TestClient_CheckStatus_GetDetailsError(t *testing.T) {
	f := newFakeDocker(t)
	f.Handle("GET", "/containers/c1/json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "daemon down", http.StatusInternalServerError)
	})
	cfg := testConfig()
	cfg.HealthCheck.StartRetry = 1
	c := newClientFor(t, f.Server(), cfg)

	err := c.CheckStatus(context.Background(), "c1")
	if err == nil || !strings.Contains(err.Error(), "failed to get container details") {
		t.Fatalf("err = %v, want wrapping of the inspect failure", err)
	}
}

func TestIsTCPHost(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{"unix:///var/run/docker.sock", false},
		{"npipe:////./pipe/docker_engine", false},
		{"ssh://user@host", false},
		{"tcp://127.0.0.1:2375", true},
		{"tcp://docker.example.com:2376", true},
		{"https://docker.example.com:2376", true},
		{"TCP://127.0.0.1:2375", true},
		{"", false},
		{"docker.example.com:2376", false},
	}
	for _, tc := range cases {
		if got := isTCPHost(tc.host); got != tc.want {
			t.Errorf("isTCPHost(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestCreateClient_UnixIgnoresEnvTLS(t *testing.T) {
	t.Setenv("DOCKER_CERT_PATH", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("DOCKER_TLS_VERIFY", "1")

	cli, err := CreateClient(Config{Host: "unix:///var/run/docker.sock", Timeout: time.Second})
	if err != nil {
		t.Fatalf("CreateClient(unix) must not read TLS env: %v", err)
	}
	cli.CloseClient()
}

func TestCreateClient_TCPUsesEnvTLS(t *testing.T) {
	t.Setenv("DOCKER_CERT_PATH", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("DOCKER_TLS_VERIFY", "1")

	if _, err := CreateClient(Config{Host: "tcp://127.0.0.1:2375", Timeout: time.Second}); err == nil {
		t.Fatal("CreateClient(tcp) must fail when DOCKER_CERT_PATH points at missing certs")
	}
}

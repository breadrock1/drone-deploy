package routes_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
	"drone-deploy/tests/common"
)

var errBoom = errors.New("boom")

func TestGetImagesRoute(t *testing.T) {
	tests := []struct {
		name       string
		images     []kernel.ImageSummary
		imagesErr  error
		wantStatus int
	}{
		{
			name:       "success",
			images:     []kernel.ImageSummary{{ID: "sha256:1", RepoTags: []string{"reg/app:1.0"}}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "docker error",
			imagesErr:  errBoom,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := common.InitTestAppEnvironment(t)
			env.Manager.On("GetImages", mock.Anything).Return(tc.images, tc.imagesErr)
			appServer := env.BuildAppServer()

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/instances/main/images", nil)
			resp, err := appServer.Server.Test(req, -1)
			assert.NoError(t, err, "request failed")
			assert.Equal(t, tc.wantStatus, resp.StatusCode, "unexpected status code")
			env.Manager.AssertNumberOfCalls(t, "GetImages", 1)
		})
	}
}

func TestAddImageRoute(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		pullErr       error
		wantStatus    int
		wantPullCalls int
	}{
		{
			name:          "success",
			body:          `{"tag":"reg/app:1.0"}`,
			wantStatus:    http.StatusOK,
			wantPullCalls: 1,
		},
		{
			name:          "docker error",
			body:          `{"tag":"reg/app:1.0"}`,
			pullErr:       errBoom,
			wantStatus:    http.StatusInternalServerError,
			wantPullCalls: 1,
		},
		{
			name:       "missing tag",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "malformed json",
			body:       `{nope`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := common.InitTestAppEnvironment(t)
			if tc.wantPullCalls > 0 {
				env.Manager.On("PullImage", mock.Anything, "reg/app:1.0").Return(tc.pullErr)
			}
			appServer := env.BuildAppServer()

			req := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodPost,
				"/api/v1/instances/main/images/add",
				bytes.NewBufferString(tc.body),
			)
			req.Header.Set("Content-Type", "application/json")
			resp, err := appServer.Server.Test(req, -1)
			assert.NoError(t, err, "request failed")
			assert.Equal(t, tc.wantStatus, resp.StatusCode, "unexpected status code")
			env.Manager.AssertNumberOfCalls(t, "PullImage", tc.wantPullCalls)
		})
	}
}

func TestGetContainersRoute(t *testing.T) {
	tests := []struct {
		name          string
		containers    []manager.ContainerInfo
		containersErr error
		wantStatus    int
	}{
		{
			name:       "success",
			containers: []manager.ContainerInfo{{ContainerID: "c1", ContainerName: "/web", ImageTag: "reg/app:1.0"}},
			wantStatus: http.StatusOK,
		},
		{
			name:          "docker error",
			containersErr: errBoom,
			wantStatus:    http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := common.InitTestAppEnvironment(t)
			env.Manager.On("ListContainers", mock.Anything).Return(tc.containers, tc.containersErr)
			appServer := env.BuildAppServer()

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/instances/main/containers", nil)
			resp, err := appServer.Server.Test(req, -1)
			assert.NoError(t, err, "request failed")
			assert.Equal(t, tc.wantStatus, resp.StatusCode, "unexpected status code")
			env.Manager.AssertNumberOfCalls(t, "ListContainers", 1)
		})
	}
}

// TestDockerRoutes_MissingInstanceID exercises the 400 branch of every docker
// handler when instance_id is absent. Fiber refuses to route an empty path
// segment, so each handler is invoked through an alias route that carries an
// unrelated param.
func TestDockerRoutes_MissingInstanceID(t *testing.T) {
	env := common.InitTestAppEnvironment(t)
	appServer := env.BuildAppServer()

	appServer.Server.Get("/noinstance/:other", appServer.GetImages)
	appServer.Server.Post("/noinstance/:other/images", appServer.AddImage)
	appServer.Server.Get("/noinstance/:other/containers", appServer.GetContainers)
	// :instance_id is present but :container_id is missing, so the restart
	// handler fails on the container_id validation branch.
	appServer.Server.Post("/noinstance/:instance_id/restart", appServer.RestartContainer)
	appServer.Server.Post("/noinstance/:other/containers/:cid/restart", appServer.RestartContainer)

	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"get images", http.MethodGet, "/noinstance/x"},
		{"add image", http.MethodPost, "/noinstance/x/images"},
		{"get containers", http.MethodGet, "/noinstance/x/containers"},
		{"restart container", http.MethodPost, "/noinstance/x/containers/c1/restart"},
		{"restart container without container_id", http.MethodPost, "/noinstance/x/restart"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, nil)
			resp, err := appServer.Server.Test(req, -1)
			assert.NoError(t, err, "request failed")
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "unexpected status code")
		})
	}
}

func TestRestartContainerRoute(t *testing.T) {
	tests := []struct {
		name       string
		restartErr error
		wantStatus int
	}{
		{name: "success", wantStatus: http.StatusOK},
		{name: "docker error", restartErr: errBoom, wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := common.InitTestAppEnvironment(t)
			env.Manager.On("RestartContainer", mock.Anything, "c1").Return(tc.restartErr)
			appServer := env.BuildAppServer()

			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/instances/main/containers/c1/restart", nil)
			resp, err := appServer.Server.Test(req, -1)
			assert.NoError(t, err, "request failed")
			assert.Equal(t, tc.wantStatus, resp.StatusCode, "unexpected status code")
			env.Manager.AssertNumberOfCalls(t, "RestartContainer", 1)
		})
	}
}

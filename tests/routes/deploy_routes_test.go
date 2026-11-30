package routes_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"
	"drone-deploy/tests/common"
)

func TestReleaseDeployRoute(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env := common.InitTestAppEnvironment(t)
		env.Manager.On("GetContainers", mock.Anything, "web").
			Return([]manager.ContainerInfo{{ContainerID: "c1"}}, nil)
		env.Manager.On("GetDetails", mock.Anything, "c1").
			Return(common.InspectEntity("c1", "reg/app:old"), nil)
		env.Manager.On("PullImage", mock.Anything, "reg/app:new").Return(nil)
		env.Manager.On("RemoveContainer", mock.Anything, "c1").Return(nil)
		env.Manager.On("BuildContainer", mock.Anything, "reg/app:new", mock.Anything).
			Return(kernel.ContainerID("c1-new"), nil)
		env.Manager.On("StartContainer", mock.Anything, "c1-new").Return(nil)
		env.Manager.On("CheckStatus", mock.Anything, mock.Anything).Return(nil)
		appServer := env.BuildAppServer()

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/v1/instances/main/release",
			bytes.NewBufferString(`{"project":"p","service":"web","container":"app","image":"reg/app:new"}`),
		)
		req.Header.Set("Content-Type", "application/json")
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusOK, resp.StatusCode, "unexpected status code")
		assert.Contains(t, string(readBody(t, resp)), "release deploy has been finished")

		env.Manager.AssertNumberOfCalls(t, "GetContainers", 1)
		env.Manager.AssertNumberOfCalls(t, "CheckStatus", 1)
	})

	t.Run("docker error", func(t *testing.T) {
		env := common.InitTestAppEnvironment(t)
		env.Manager.On("GetContainers", mock.Anything, "web").Return(nil, errBoom)
		appServer := env.BuildAppServer()

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/v1/instances/main/release",
			bytes.NewBufferString(`{"project":"p","service":"web","container":"app","image":"reg/app:new"}`),
		)
		req.Header.Set("Content-Type", "application/json")
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, "unexpected status code")
		env.Manager.AssertNumberOfCalls(t, "GetContainers", 1)
	})

	t.Run("missing service", func(t *testing.T) {
		env := common.InitTestAppEnvironment(t)
		appServer := env.BuildAppServer()

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/v1/instances/main/release",
			bytes.NewBufferString(`{"image":"reg/app:new"}`),
		)
		req.Header.Set("Content-Type", "application/json")
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "unexpected status code")
		env.Manager.AssertNumberOfCalls(t, "GetContainers", 0)
	})

	t.Run("missing instance id", func(t *testing.T) {
		// Fiber cannot route an empty path segment, so release is invoked
		// through an alias route without the instance_id param.
		env := common.InitTestAppEnvironment(t)
		appServer := env.BuildAppServer()
		appServer.Server.Post("/noinstance/:other", appServer.ReleaseDeploy)

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/noinstance/x",
			bytes.NewBufferString(`{"service":"web","image":"reg/app:new"}`),
		)
		req.Header.Set("Content-Type", "application/json")
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "unexpected status code")
		env.Manager.AssertNumberOfCalls(t, "GetContainers", 0)
	})
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return buf.Bytes()
}

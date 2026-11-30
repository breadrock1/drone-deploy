package routes_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"drone-deploy/tests/common"
)

func TestSystemRoutes(t *testing.T) {
	env := common.InitTestAppEnvironment(t)
	appServer := env.BuildAppServer()

	t.Run("home", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusOK, resp.StatusCode, "unexpected status code")
		assert.Equal(t, "deploy-server is running", string(readBody(t, resp)))
	})

	t.Run("health", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil)
		resp, err := appServer.Server.Test(req, -1)
		assert.NoError(t, err, "request failed")
		assert.Equal(t, http.StatusOK, resp.StatusCode, "unexpected status code")
	})
}

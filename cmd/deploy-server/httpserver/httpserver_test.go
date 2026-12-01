package httpserver

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	otlp_go "github.com/breadrock1/otlp-go/otlp"

	"drone-deploy/internal/application/usecase"
)

// newTestServer builds a Server with empty managers; it is enough to exercise
// the server lifecycle (no request touches the managers).
func newTestServer(t *testing.T) *Server {
	t.Helper()
	return SetupServer(otlp_go.OtlpConfig{}, usecase.NewDockerManager(nil), usecase.NewDeployManager(nil))
}

func TestServer_StartAndShutdown(t *testing.T) {
	srv := newTestServer(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()

	go func() {
		_ = srv.Start(Config{Address: addr})
	}()

	// Wait until the listener accepts connections, then shut the server down.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestServer_Start_ListenError(t *testing.T) {
	srv := newTestServer(t)

	// Occupy a port so Listen fails immediately.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()

	err = srv.Start(Config{Address: ln.Addr().String()})
	if err == nil {
		t.Fatal("expected Listen to fail on an occupied port")
	}
	if !strings.Contains(err.Error(), "failed to start server") {
		t.Errorf("err = %v, want it to wrap the listen failure", err)
	}
}

func TestSetupServer_ServesBookWhenPresent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, indexHtmlFileName), []byte("BOOK"), 0o600); err != nil {
		t.Fatalf("write index: %v", err)
	}
	prev := staticDirPath
	staticDirPath = dir
	t.Cleanup(func() { staticDirPath = prev })

	srv := newTestServer(t)

	resp, err := srv.Server.Test(httptest.NewRequest(http.MethodGet, "/", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "BOOK" {
		t.Fatalf("body = %q, want BOOK", body)
	}

	// Static must fall through to routes registered after it.
	for _, path := range []string{"/health", "/metrics", "/api/swagger/index.html"} {
		got, reqErr := srv.Server.Test(httptest.NewRequest(http.MethodGet, path, nil), -1)
		if reqErr != nil {
			t.Fatalf("%s request: %v", path, reqErr)
		}
		if got.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, got.StatusCode)
		}
	}
}

func TestSetupServer_FallsBackToHomeWithoutBook(t *testing.T) {
	prev := staticDirPath
	staticDirPath = t.TempDir()
	t.Cleanup(func() { staticDirPath = prev })

	srv := newTestServer(t)

	resp, err := srv.Server.Test(httptest.NewRequest(http.MethodGet, "/", nil), -1)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "deploy-server is running" {
		t.Fatalf("body = %q, want the plain status string", body)
	}
}

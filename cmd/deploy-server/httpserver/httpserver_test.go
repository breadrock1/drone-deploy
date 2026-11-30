package httpserver

import (
	"context"
	"net"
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

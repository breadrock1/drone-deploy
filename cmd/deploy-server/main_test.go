package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func buildServerBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "deploy-server")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "." // package source dir (the test's cwd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func writeServerConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "development.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return dir
}

func TestMain_GracefulShutdownOnSigterm(t *testing.T) {
	bin := buildServerBinary(t)
	dir := writeServerConfig(t, "[server.http]\naddress = \"127.0.0.1:0\"\n")

	// os/exec writes stdout/stderr straight into the file, so polling it from
	// the test goroutine is race-free.
	outPath := filepath.Join(t.TempDir(), "out.log")
	outFile, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create out file: %v", err)
	}
	defer outFile.Close()

	cmd := exec.Command(bin)
	cmd.Dir = dir
	cmd.Stdout = outFile
	cmd.Stderr = outFile
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	// Wait until the server signals it started, with a hard deadline.
	started := false
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(outPath)
		if strings.Contains(string(data), "http server") {
			started = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !started {
		_ = cmd.Process.Kill()
		data, _ := os.ReadFile(outPath)
		t.Fatalf("server did not start in time\n%s", data)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("send SIGTERM: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case werr := <-done:
		if werr != nil {
			data, _ := os.ReadFile(outPath)
			t.Fatalf("process exited with an error: %v\n%s", werr, data)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		data, _ := os.ReadFile(outPath)
		t.Fatalf("process did not shut down in time\n%s", data)
	}

	data, _ := os.ReadFile(outPath)
	if !strings.Contains(string(data), "starting http server") {
		t.Errorf("missing start log:\n%s", data)
	}
	if !strings.Contains(string(data), "shutdown successfully") {
		t.Errorf("missing graceful shutdown log:\n%s", data)
	}
}

func TestMain_InvalidConfigExitsOne(t *testing.T) {
	bin := buildServerBinary(t)
	dir := writeServerConfig(t, "[unclosed")

	cmd := exec.Command(bin)
	cmd.Dir = dir
	err := cmd.Run()
	if err == nil {
		t.Fatal("expected a non-zero exit for an invalid config")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("exit = %v, want code 1", err)
	}
}

func TestMain_HelpExitsZero(t *testing.T) {
	bin := buildServerBinary(t)
	out, err := exec.Command(bin, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("--help exited with an error: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "--dotenv") {
		t.Errorf("help does not mention --dotenv:\n%s", out)
	}
}

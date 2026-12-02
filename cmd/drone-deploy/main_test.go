package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildBinary compiles the current package into a temp binary.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "drone-deploy")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "." // package source dir (the test's cwd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// writeDevConfig places a development.toml into a fresh temp dir and returns it.
func writeDevConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "development.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return dir
}

func TestMain_ReleaseDeployFailsForUnknownInstance(t *testing.T) {
	bin := buildBinary(t)
	dir := writeDevConfig(t, "[deploy]\nservice = \"web\"\nimage = \"img:1\"\ninstance_id = \"\"\n")

	cmd := exec.Command(bin)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("binary exited with an error: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "release deploy failed") {
		t.Errorf("output does not mention the failed release deploy:\n%s", out)
	}
}

func TestMain_InvalidConfigExitsOne(t *testing.T) {
	bin := buildBinary(t)
	dir := writeDevConfig(t, "[unclosed")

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

// TestMain_InProcess exercises main() directly (so it is covered by the
// coverage instrumentation). With a valid config and no docker instances the
// release fails on the unknown instance and main returns without os.Exit —
// which keeps the in-process call safe.
func TestMain_InProcess(t *testing.T) {
	dir := writeDevConfig(t, "[deploy]\nservice = \"web\"\nimage = \"img:1\"\ninstance_id = \"\"\n")
	prev, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	main() // must not call os.Exit for this configuration
}

func TestMain_HelpExitsZero(t *testing.T) {
	bin := buildBinary(t)
	out, err := exec.Command(bin, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("--help exited with an error: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "--instance-id") {
		t.Errorf("help does not mention --instance-id:\n%s", out)
	}
}

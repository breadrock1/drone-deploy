package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecute_RunsAndAppliesInstanceFlag(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": `
[deploy]
service = "web"
image = "img-file"
instance_id = "file-instance"
`,
	})
	t.Setenv("PLUGIN_DEPLOY_IMAGE", "img-env")

	// The CLI flag takes priority over deploy.instance_id from config/env.
	launchServer.SetArgs([]string{"--instance-id", "cli-instance"})
	launchServer.SetOut(os.Stdout)
	launchServer.SetErr(os.Stderr)
	t.Cleanup(func() { launchServer.SetArgs(nil) })

	cfg := Execute()
	if cfg == nil {
		t.Fatal("Execute returned a nil config")
	}
	if cfg.Deploy.InstanceID != "cli-instance" {
		t.Errorf("deploy.instance_id = %q, want CLI flag value %q", cfg.Deploy.InstanceID, "cli-instance")
	}
	if cfg.Deploy.Image != "img-env" {
		t.Errorf("deploy.image = %q, want env value %q", cfg.Deploy.Image, "img-env")
	}
	if cfg.Deploy.Service != "web" {
		t.Errorf("deploy.service = %q, want file value %q", cfg.Deploy.Service, "web")
	}
}

func TestExecute_DotenvMissingIsHarmless(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": "[server.http]\naddress = \":8080\"\n",
	})

	// --dotenv without a .env file just logs a warning and still runs.
	launchServer.SetArgs([]string{"--dotenv"})
	launchServer.SetOut(os.Stdout)
	launchServer.SetErr(os.Stderr)
	t.Cleanup(func() { launchServer.SetArgs(nil) })

	cfg := Execute()
	if cfg == nil {
		t.Fatal("Execute returned a nil config")
	}
	if cfg.Server.Http.Address != ":8080" {
		t.Errorf("server.http.address = %q, want :8080", cfg.Server.Http.Address)
	}
}

// runInTempDir chdirs into a fresh temp directory (populated with the given
// files) for the duration of the test and restores the previous working
// directory afterwards.
func runInTempDir(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	prev, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
}

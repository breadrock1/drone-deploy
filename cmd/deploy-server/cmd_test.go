package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecute_LoadsConfig(t *testing.T) {
	runInTempDir(t, map[string]string{"development.toml": "[server.http]\naddress = \":8080\"\n"})
	launchServer.Flags().Set("dotenv", "false")
	launchServer.SetArgs([]string{})
	t.Cleanup(func() { launchServer.SetArgs(nil) })

	cfg := Execute()
	if cfg == nil || cfg.Server.Http.Address != ":8080" {
		t.Fatalf("config = %+v, want address :8080", cfg)
	}
}

func TestExecute_IgnoresDotenvWithoutFlag(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": "[server.http]\naddress = \":8080\"\n",
		".env":             "PLUGIN_HTTP_ADDRESS=:9999\n",
	})
	unsetEnv(t, "PLUGIN_HTTP_ADDRESS")
	launchServer.Flags().Set("dotenv", "false")
	launchServer.SetArgs([]string{})
	t.Cleanup(func() { launchServer.SetArgs(nil) })

	cfg := Execute()
	if cfg.Server.Http.Address != ":8080" {
		t.Fatalf("address = %q, want file value :8080", cfg.Server.Http.Address)
	}
}

func TestExecute_DotenvLoadsWithFlag(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": "[server.http]\naddress = \":8080\"\n",
		".env":             "PLUGIN_HTTP_ADDRESS=:9999\n",
	})
	unsetEnv(t, "PLUGIN_HTTP_ADDRESS")
	launchServer.Flags().Set("dotenv", "false")
	launchServer.SetArgs([]string{"--dotenv"})
	t.Cleanup(func() { launchServer.SetArgs(nil) })

	cfg := Execute()
	if cfg.Server.Http.Address != ":9999" {
		t.Fatalf("address = %q, want .env value :9999", cfg.Server.Http.Address)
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

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	prev, ok := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if ok {
			_ = os.Setenv(key, prev)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

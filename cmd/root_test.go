package cmd

import (
	"os"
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
	rootCmd.SetArgs([]string{"--instance-id", "cli-instance"})
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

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
	rootCmd.SetArgs([]string{"--dotenv"})
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	cfg := Execute()
	if cfg == nil {
		t.Fatal("Execute returned a nil config")
	}
	if cfg.Server.Http.Address != ":8080" {
		t.Errorf("server.http.address = %q, want :8080", cfg.Server.Http.Address)
	}
}

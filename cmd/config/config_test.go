package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"drone-deploy/internal/application/services/manager"

	"github.com/spf13/viper"
)

func unmarshalConfig(t *testing.T, toml string) *Config {
	t.Helper()
	v := viper.New()
	v.SetConfigType("toml")
	if err := v.ReadConfig(strings.NewReader(toml)); err != nil {
		t.Fatalf("ReadConfig: %v", err)
	}
	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return cfg
}

const instancesToml = `
[[docker.instances]]
id = "main"
host = "unix:///var/run/docker.sock"
timeout = "100s"

[docker.instances.registry]
host = "dev.sova.local:5000"
username = "sova"
password = "12345678"

[docker.instances.healthcheck]
start_retry = 5
retry_delay = "5s"

[[docker.instances]]
id = "worker"
host = "tcp://127.0.0.1:2375"
timeout = "10s"
`

func TestUnmarshal_DockerInstances(t *testing.T) {
	cfg := unmarshalConfig(t, instancesToml)
	if len(cfg.Docker.Instances) != 2 {
		t.Fatalf("instances = %d, want 2", len(cfg.Docker.Instances))
	}
	main := cfg.Docker.Instances[0]
	if main.ID != "main" || main.Host != "unix:///var/run/docker.sock" || main.Timeout != 100*time.Second {
		t.Errorf("instance[0] = %+v", main)
	}
	if main.Registry.Host != "dev.sova.local:5000" || main.Registry.Username != "sova" {
		t.Errorf("registry = %+v", main.Registry)
	}
	if main.HealthCheck.StartRetry != 5 || main.HealthCheck.RetryDelay != 5*time.Second {
		t.Errorf("healthcheck = %+v", main.HealthCheck)
	}
	worker := cfg.Docker.Instances[1]
	if worker.ID != "worker" || worker.Host != "tcp://127.0.0.1:2375" {
		t.Errorf("instance[1] = %+v", worker)
	}
}

func TestUnmarshal_DeployInstanceID(t *testing.T) {
	const toml = "[deploy]\ninstance_id = \"edge\"\nservice = \"web\"\n"
	cfg := unmarshalConfig(t, toml)
	if cfg.Deploy.InstanceID != "edge" {
		t.Errorf("deploy.instance_id = %q, want edge", cfg.Deploy.InstanceID)
	}
}

// Review Focus #3 (RULE AFTER RULING): viper НЕ применяет override по числовому
// ключу массива (docker.instances.0.host) — `v.Set("docker.instances.0.host",
// ...)` не ложится в Instances[0].Host. Поэтому env-биндинги docker.instances.0.*
// из setupEnv УБРАНЫ (конфиг демонов только из файла) — см. ruling в отчёте.
// Позитивный кейс: первый экземпляр пула конфигурируется из файла.
func TestEnvFirstInstanceIndex(t *testing.T) {
	cfg := unmarshalConfig(t, instancesToml)
	if len(cfg.Docker.Instances) != 2 {
		t.Fatalf("instances = %d, want 2", len(cfg.Docker.Instances))
	}
	if got := cfg.Docker.Instances[0].Host; got != "unix:///var/run/docker.sock" {
		t.Errorf("instances[0].host = %q, want file value (env override is not supported)", got)
	}
}

func TestDeployConfig_ToDockerParams(t *testing.T) {
	d := DeployConfig{Project: "p", Service: "web", Container: "app", Image: "img:1", InstanceID: "x"}
	got := d.ToDockerParams()
	want := manager.DeployParams{Project: "p", Service: "web", Container: "app", Image: "img:1"}
	if got != want {
		t.Errorf("ToDockerParams() = %+v, want %+v", got, want)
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

func TestInitConfig_FileAndEnvPrecedence(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": `
[server.http]
address = ":8080"

[deploy]
image = "img-file"
instance_id = "file-instance"
`,
	})
	// Bound env vars must override the values coming from the config file.
	t.Setenv("PLUGIN_DEPLOY_IMAGE", "img-env")
	t.Setenv("PLUGIN_INSTANCE_ID", "env-instance")
	t.Setenv("PLUGIN_HTTP_ADDRESS", ":9090")

	cfg, err := InitConfig()
	if err != nil {
		t.Fatalf("InitConfig: %v", err)
	}
	if cfg.Deploy.Image != "img-env" {
		t.Errorf("deploy.image = %q, want env value %q", cfg.Deploy.Image, "img-env")
	}
	if cfg.Deploy.InstanceID != "env-instance" {
		t.Errorf("deploy.instance_id = %q, want env value %q", cfg.Deploy.InstanceID, "env-instance")
	}
	if cfg.Server.Http.Address != ":9090" {
		t.Errorf("server.http.address = %q, want env value %q", cfg.Server.Http.Address, ":9090")
	}
}

func TestInitConfig_FileValuesWithoutEnv(t *testing.T) {
	runInTempDir(t, map[string]string{
		"development.toml": `
[server.http]
address = ":8080"

[deploy]
image = "img-file"
`,
	})

	cfg, err := InitConfig()
	if err != nil {
		t.Fatalf("InitConfig: %v", err)
	}
	if cfg.Server.Http.Address != ":8080" {
		t.Errorf("server.http.address = %q, want file value %q", cfg.Server.Http.Address, ":8080")
	}
	if cfg.Deploy.Image != "img-file" {
		t.Errorf("deploy.image = %q, want file value %q", cfg.Deploy.Image, "img-file")
	}
}

func TestInitConfig_MissingFileUsesEnv(t *testing.T) {
	runInTempDir(t, nil)
	t.Setenv("PLUGIN_HTTP_ADDRESS", ":8383")

	cfg, err := InitConfig()
	if err != nil {
		t.Fatalf("InitConfig: %v", err)
	}
	if cfg == nil {
		t.Fatal("InitConfig returned nil config")
	}
	if cfg.Server.Http.Address != ":8383" {
		t.Errorf("server.http.address = %q, want env value %q", cfg.Server.Http.Address, ":8383")
	}
}

func TestInitConfig_BrokenFileReturnsError(t *testing.T) {
	runInTempDir(t, map[string]string{"development.toml": "[unclosed"})

	if _, err := InitConfig(); err == nil {
		t.Fatal("expected an error for an unparseable config file")
	} else if !strings.Contains(err.Error(), "error reading config file") {
		t.Errorf("err = %v, want it to wrap the config read failure", err)
	}
}

func TestInitConfig_UnmarshalError(t *testing.T) {
	// timeout is a time.Duration; an undecodable value makes viper.Unmarshal fail.
	runInTempDir(t, map[string]string{
		"development.toml": "[[docker.instances]]\nid = \"a\"\ntimeout = \"bogus\"\n",
	})

	if _, err := InitConfig(); err == nil {
		t.Fatal("expected an error for an undecodable config value")
	} else if !strings.Contains(err.Error(), "failed while unmarshaling config") {
		t.Errorf("err = %v, want it to wrap the unmarshal failure", err)
	}
}

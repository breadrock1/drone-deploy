package docker

import (
	"encoding/base64"
	"fmt"
	"time"
)

type Config struct {
	// Host address of the docker daemon: unix:///var/run/docker.sock,
	// tcp://host:2376 or https://host:2376. TLS for tcp/https comes from
	// DOCKER_CERT_PATH / DOCKER_TLS_VERIFY. ssh:// is not supported by the
	// client; use an SSH tunnel that exposes a local unix socket instead.
	Host        string            `mapstructure:"host"`
	Timeout     time.Duration     `mapstructure:"timeout"`
	Registry    RegistryConfig    `mapstructure:"registry"`
	HealthCheck HealthCheckConfig `mapstructure:"healthcheck"`
}

type HealthCheckConfig struct {
	StartRetry int           `mapstructure:"start_retry"`
	RetryDelay time.Duration `mapstructure:"retry_delay"`
}

type RegistryConfig struct {
	Host     string `mapstructure:"host"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
}

func (r *RegistryConfig) GetRegistryAuth() string {
	credString := fmt.Sprintf("%s:%s", r.Username, r.Password)
	return base64.RawStdEncoding.EncodeToString([]byte(credString))
}

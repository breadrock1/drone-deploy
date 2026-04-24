package docker

import (
	"encoding/base64"
	"fmt"
	"time"
)

type Config struct {
	// Host socket address to docker
	// ssh://user@host or unix:///var/run/docker.sock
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

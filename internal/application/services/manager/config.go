package manager

import (
	"encoding/base64"
	"fmt"
	"time"
)

type Config struct {
	// Host address of the docker daemon: unix:///var/run/docker.sock,
	// tcp://host:2376 or https://host:2376. ssh:// is not supported by the
	// client; use an SSH tunnel that exposes a local unix socket instead.
	Host     string
	Timeout  time.Duration
	Registry RegistryConfig
}

type RegistryConfig struct {
	Host     string
	Username string
	Password string
}

func (r *RegistryConfig) GetRegistryAuth() string {
	credString := fmt.Sprintf("%s:%s", r.Username, r.Password)
	return base64.RawStdEncoding.EncodeToString([]byte(credString))
}

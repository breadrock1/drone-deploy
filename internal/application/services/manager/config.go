package manager

import (
	"encoding/base64"
	"fmt"
	"time"
)

type Config struct {
	// Host socket address to docker
	// ssh://user@host or unix:///var/run/docker.sock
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

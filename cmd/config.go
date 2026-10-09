package cmd

import (
	"fmt"
	"log/slog"
	"strings"

	"drone-deploy/cmd/deploy-server/httpserver"
	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/infrastucture/docker"

	"github.com/breadrock1/otlp-go/otlp"
	"github.com/spf13/viper"
)

const (
	serviceEnvPrefix = "PLUGIN"
)

type Config struct {
	Docker docker.Config      `mapstructure:"docker"`
	Otlp   otlp_go.OtlpConfig `mapstructure:"otlp"`
	Deploy DeployConfig       `mapstructure:"deploy"`
	Server ServerConfig       `mapstructure:"server"`
}

type ServerConfig struct {
	Http httpserver.Config `mapstructure:"http"`
}

type DeployConfig struct {
	Project   string `mapstructure:"project"`
	Service   string `mapstructure:"service"`
	Container string `mapstructure:"container"`
	Image     string `mapstructure:"image"`
}

func (d *DeployConfig) ToDockerParams() manager.DeployParams {
	return manager.DeployParams{
		Project:   d.Project,
		Service:   d.Service,
		Container: d.Container,
		Image:     d.Image,
	}
}

func InitConfig() (*Config, error) {
	viperInst := viper.New()

	viperInst.SetConfigName("development")
	viperInst.SetConfigType("toml")

	viperInst.AddConfigPath(".")
	viperInst.AddConfigPath("./configs")
	viperInst.AddConfigPath("../configs")
	viperInst.AddConfigPath("../../configs")

	if err := viperInst.ReadInConfig(); err != nil {
		//nolint
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			slog.Info("config file not found, using env vars")
		} else {
			return nil, fmt.Errorf("error reading config file: %w", err)
		}
	}

	setupEnv(viperInst)

	config := &Config{}
	if err := viperInst.Unmarshal(config); err != nil {
		confErr := fmt.Errorf("failed while unmarshaling config: %w", err)
		return config, confErr
	}

	return config, nil
}

func setupEnv(viperInst *viper.Viper) {
	viperInst.AutomaticEnv()
	viperInst.SetEnvPrefix(serviceEnvPrefix)
	viperInst.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	//nolint
	envMappings := map[string]string{
		"docker.host":              "DOCKER_HOST",
		"docker.timeout":           "DOCKER_TIMEOUT",
		"docker.registry.host":     "DOCKER_REGISTRY_HOST",
		"docker.registry.username": "DOCKER_REGISTRY_USERNAME",
		"docker.registry.password": "DOCKER_REGISTRY_PASSWORD",
		"deploy.project":           "DEPLOY_PROJECT",
		"deploy.service":           "DEPLOY_SERVICE",
		"deploy.container":         "DEPLOY_CONTAINER",
		"deploy.image":             "DEPLOY_IMAGE",
		"deploy.ports":             "DEPLOY_PORTS",
		"deploy.env":               "DEPLOY_ENV",
		"server.http.address":      "HTTP_ADDRESS",
	}

	var bindErr error
	for key, value := range envMappings {
		bindErr = viperInst.BindEnv(key, fmt.Sprintf("%s_%s", serviceEnvPrefix, value))
		if bindErr != nil {
			slog.Warn("failed to bind env var", slog.String("err", bindErr.Error()))
		}
	}
}

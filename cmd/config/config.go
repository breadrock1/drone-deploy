package config

import (
	"fmt"
	"log/slog"
	"strings"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/infrastucture/docker"

	"github.com/breadrock1/otlp-go/otlp"
	"github.com/spf13/viper"
)

const (
	serviceEnvPrefix = "PLUGIN"
)

// Config — корневая конфигурация: экземпляры docker-демонов, телеметрия,
// параметры деплоя по умолчанию и настройки HTTP-сервера.
type Config struct {
	Docker DockerConfig       `mapstructure:"docker"`
	Otlp   otlp_go.OtlpConfig `mapstructure:"otlp"`
	Deploy DeployConfig       `mapstructure:"deploy"`
	Server ServerConfig       `mapstructure:"server"`
}

// DockerConfig — список экземпляров docker-демонов.
type DockerConfig struct {
	Instances []InstanceConfig `mapstructure:"instances"`
}

// InstanceConfig — один экземпляр docker-демона: id для выбора из пула плюс
// настройки клиента (host/timeout/registry/healthcheck).
//
// host принимает unix://, tcp:// или https://. TLS для tcp/https включается
// переменными окружения DOCKER_CERT_PATH (ca.pem, cert.pem, key.pem) и
// DOCKER_TLS_VERIFY; они общие для процесса, поэтому все tcp-инстансы делят
// одну identity. Сами instances настраиваются только в TOML: viper не умеет
// переопределять элементы массива через env.
type InstanceConfig struct {
	ID            string `mapstructure:"id"`
	docker.Config `mapstructure:",squash"`
}

// ServerConfig — настройки HTTP-сервера deploy-server.
type ServerConfig struct {
	Http ServerHTTPConfig `mapstructure:"http"`
}

// ServerHTTPConfig describes the HTTP server listen address. It mirrors
// cmd/deploy-server/httpserver.Config but is defined locally so that the cmd
// package does not depend on the (deploy-server) httpserver package.
type ServerHTTPConfig struct {
	Address string `mapstructure:"address"`
}

// DeployConfig — значения по умолчанию для Drone-плагина; instance_id
// перекрывается флагом --instance-id.
type DeployConfig struct {
	Project    string `mapstructure:"project"`
	Service    string `mapstructure:"service"`
	Container  string `mapstructure:"container"`
	Image      string `mapstructure:"image"`
	InstanceID string `mapstructure:"instance_id"` // CLI: дефолт, перекрывается флагом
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
		// docker.instances.0.* — НЕ биндим: viper не применяет override по
		// числовому ключу массива (docker.instances.0.host). Демоны конфигурируются
		// только из файла (см. ruling в отчёте Task 4).
		"deploy.project":      "DEPLOY_PROJECT",
		"deploy.service":      "DEPLOY_SERVICE",
		"deploy.container":    "DEPLOY_CONTAINER",
		"deploy.image":        "DEPLOY_IMAGE",
		"deploy.instance_id":  "INSTANCE_ID",
		"server.http.address": "HTTP_ADDRESS",
	}

	var bindErr error
	for key, value := range envMappings {
		bindErr = viperInst.BindEnv(key, fmt.Sprintf("%s_%s", serviceEnvPrefix, value))
		if bindErr != nil {
			slog.Warn("failed to bind env var", slog.String("err", bindErr.Error()))
		}
	}
}

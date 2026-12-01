package docker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/shared/kernel"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
)

const ImageNameLabel = "com.docker.compose.service"

type Client struct {
	config Config
	client *client.Client
}

// isTCPHost reports whether the docker host uses a network transport that can
// carry TLS. Local transports (unix, npipe) must keep speaking plain HTTP.
func isTCPHost(host string) bool {
	scheme, _, ok := strings.Cut(host, "://")
	if !ok {
		return false
	}

	switch strings.ToLower(scheme) {
	case "tcp", "https":
		return true
	default:
		return false
	}
}

func CreateClient(config Config) (*Client, error) {
	opts := make([]client.Opt, 0, 4)
	if isTCPHost(config.Host) {
		// DOCKER_CERT_PATH / DOCKER_TLS_VERIFY are process-wide; apply them only
		// to network transports so unix-socket instances are unaffected.
		opts = append(opts, client.WithTLSClientConfigFromEnv())
	}
	opts = append(opts,
		client.WithHost(config.Host),
		client.WithTimeout(config.Timeout),
		client.WithAPIVersionNegotiation(),
	)

	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}

	dockerClient := &Client{
		config: config,
		client: cli,
	}

	return dockerClient, nil
}

func (c *Client) CloseClient() {
	if c.client == nil {
		return
	}

	err := c.client.Close()
	if err != nil {
		slog.Error("failed to close docker client", slog.String("err", err.Error()))
	}
}

func (c *Client) PullImage(ctx kernel.Ctx, imageTag kernel.ImageTag) error {
	pullOptions := image.PullOptions{
		RegistryAuth: c.config.Registry.GetRegistryAuth(),
	}

	reader, err := c.client.ImagePull(ctx, imageTag, pullOptions)
	if err != nil {
		return fmt.Errorf("failed to pull image: %w", err)
	}
	//nolint
	defer reader.Close()

	dec := json.NewDecoder(reader)
	for {
		var msg map[string]any
		if err := dec.Decode(&msg); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("failed to decode image pull response: %w", err)
		}

		// A failed pull (e.g. manifest not found) is reported by the daemon
		// inside the stream as a regular message with an "error" field rather
		// than as an HTTP error status — surface it instead of reporting the
		// pull as successful.
		if errMsg := pullStreamError(msg); errMsg != nil {
			return fmt.Errorf("failed to pull image: %w", errMsg)
		}

		if status, ok := msg["status"]; ok {
			fmt.Printf("pull status: %v", status)
		}
	}

	return nil
}

// pullStreamError extracts an error message from a docker pull stream message,
// or returns nil when the message does not describe a failure.
func pullStreamError(msg map[string]any) error {
	if rawErr, ok := msg["error"]; ok {
		if errText, ok := rawErr.(string); ok && errText != "" {
			return errors.New(errText)
		}
	}

	if detail, ok := msg["errorDetail"].(map[string]any); ok {
		if errText, ok := detail["message"].(string); ok && errText != "" {
			return errors.New(errText)
		}
	}

	return nil
}

func (c *Client) GetImages(ctx kernel.Ctx) ([]kernel.ImageSummary, error) {
	imageList, err := c.client.ImageList(ctx, image.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to load images list: %w", err)
	}

	return imageList, nil
}

func (c *Client) ListContainers(ctx kernel.Ctx) ([]manager.ContainerInfo, error) {
	containerList, err := c.client.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to load containers list: %w", err)
	}

	containerInfo := IntoContainerInfo(containerList)

	return containerInfo, nil
}

func (c *Client) RestartContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	err := c.client.ContainerRestart(ctx, containerID, container.StopOptions{})
	if err != nil {
		return fmt.Errorf("failed to restart container: %w", err)
	}

	return nil
}

func (c *Client) GetContainers(ctx kernel.Ctx, service kernel.ServiceName) ([]manager.ContainerInfo, error) {
	serviceNameLabel := fmt.Sprintf("%s=%s", ImageNameLabel, service)
	listOptions := container.ListOptions{
		All: true,
		Filters: filters.NewArgs(
			filters.Arg("label", serviceNameLabel),
		),
	}

	containerList, err := c.client.ContainerList(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to load containers list: %w", err)
	}

	containerInfo := IntoContainerInfo(containerList)

	return containerInfo, nil
}

func (c *Client) GetDetails(ctx kernel.Ctx, containerID kernel.ContainerID) (kernel.ContainerDetailsEntity, error) {
	var details container.InspectResponse
	details, err := c.client.ContainerInspect(ctx, containerID)
	if err != nil {
		return details, fmt.Errorf("failed to inspect container: %w", err)
	}

	return details, nil
}

func (c *Client) StopContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	// The docker stop API takes the timeout in seconds (see container.StopOptions).
	timeout := int(c.config.Timeout.Seconds())
	stopOptions := container.StopOptions{
		Timeout: &timeout,
	}
	err := c.client.ContainerStop(ctx, containerID, stopOptions)
	if err != nil {
		return fmt.Errorf("failed to stop container: %w", err)
	}

	return nil
}

func (c *Client) RemoveContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	removeOptions := container.RemoveOptions{
		Force: true,
	}

	err := c.client.ContainerRemove(ctx, containerID, removeOptions)
	if err != nil {
		return fmt.Errorf("failed to remove container: %w", err)
	}

	return nil
}

func (c *Client) BuildContainer(ctx kernel.Ctx, imageTag kernel.ImageTag, settings kernel.ContainerDetails) (kernel.ContainerID, error) {
	containerConfig := &container.Config{
		Image:      imageTag,
		Env:        settings.EnvVars,
		Cmd:        settings.Command,
		Entrypoint: settings.Entrypoint,
		Labels:     settings.Labels,
	}

	hostConfig := &container.HostConfig{
		AutoRemove:   false,
		PortBindings: settings.PortBindings,
		Mounts:       settings.Mounts,
		NetworkMode:  settings.NetworkMode,
		RestartPolicy: container.RestartPolicy{
			Name: "unless-stopped",
		},
	}

	networkingConfig := &network.NetworkingConfig{
		EndpointsConfig: settings.Networks,
	}

	response, err := c.client.ContainerCreate(
		ctx,
		containerConfig,
		hostConfig,
		networkingConfig,
		nil,
		settings.ContainerName,
	)

	if err != nil {
		return "", fmt.Errorf("failed to create container: %w", err)
	}

	return response.ID, nil
}

func (c *Client) StartContainer(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	err := c.client.ContainerStart(ctx, containerID, container.StartOptions{})
	if err != nil {
		return fmt.Errorf("failed to start container: %w", err)
	}

	return nil
}

func (c *Client) CheckStatus(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	var err error
	for retry := c.config.HealthCheck.StartRetry; retry > 0; retry-- {
		err = c.checkContainerStatus(ctx, containerID)
		if err != nil {
			slog.Error("check new image version container error status",
				slog.String("container", containerID),
				slog.Int("retry", retry),
				slog.String("err", err.Error()),
			)

			time.Sleep(c.config.HealthCheck.RetryDelay)
			continue
		}

		slog.Info("new image version container is running",
			slog.String("container", containerID),
		)
		break
	}

	return err
}

func (c *Client) checkContainerStatus(ctx kernel.Ctx, containerID kernel.ContainerID) error {
	details, err := c.GetDetails(ctx, containerID)
	if err != nil {
		return fmt.Errorf("failed to get container details: %w", err)
	}

	switch details.State.Status {
	case "restarting":
		fallthrough
	case "exited":
		return fmt.Errorf("container %s is exited", containerID)
	default:
		return nil
	}
}

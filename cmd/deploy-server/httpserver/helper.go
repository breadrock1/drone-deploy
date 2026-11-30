package httpserver

import (
	"fmt"

	"github.com/gofiber/fiber/v2"

	"drone-deploy/cmd/deploy-server/httpserver/form"
)

func ExtractContainerIDParameter(eCtx *fiber.Ctx) (string, error) {
	containerID := eCtx.Params("container_id")
	if containerID == "" {
		return "", fmt.Errorf("container_id parameter is required")
	}

	return containerID, nil
}

func ExtractInstanceIDParameter(eCtx *fiber.Ctx) (string, error) {
	instanceID := eCtx.Params("instance_id")
	if instanceID == "" {
		return "", fmt.Errorf("instance_id parameter is required")
	}

	return instanceID, nil
}

func ExtractAddImageForm(eCtx *fiber.Ctx) (*form.AddImageForm, error) {
	var jsonForm form.AddImageForm
	if err := eCtx.BodyParser(&jsonForm); err != nil {
		return nil, fmt.Errorf("failed to parse add image form: %w", err)
	}

	if jsonForm.Tag == "" {
		return nil, fmt.Errorf("tag field is required")
	}

	return &jsonForm, nil
}

func ExtractDeployForm(eCtx *fiber.Ctx) (*form.DeployForm, error) {
	var jsonForm form.DeployForm
	if err := eCtx.BodyParser(&jsonForm); err != nil {
		return nil, fmt.Errorf("failed to parse deploy form: %w", err)
	}

	if jsonForm.Service == "" || jsonForm.Image == "" {
		return nil, fmt.Errorf("service and image fields are required")
	}

	return &jsonForm, nil
}

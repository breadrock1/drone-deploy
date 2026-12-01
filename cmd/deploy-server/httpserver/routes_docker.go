package httpserver

import (
	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"drone-deploy/cmd/deploy-server/httpserver/form"
)

func (s *Server) CreateDockerGroup(group fiber.Router) {
	group.Get("/images", s.GetImages)
	group.Post("/images/add", s.AddImage)
	group.Get("/containers", s.GetContainers)
	group.Post("/containers/:container_id/restart", s.RestartContainer)
}

// GetImages
// @Summary Load docker images list
// @Description Lists every image known to the selected docker daemon, including dangling ones. Returns 400 when instance_id is missing and 500 when the daemon cannot be reached.
// @ID get-images
// @Tags images
// @Produce  json
// @Param instance_id path string true "Docker instance id" example(main)
// @Success 200 {object} []form.ImageSchema "Loaded images info"
// @Failure	400 {object} form.BadRequestError "Missing or invalid path parameter"
// @Failure	500 {object} form.InternalServerError "Internal server error"
// @Router /api/v1/instances/{instance_id}/images [get]
func (s *Server) GetImages(eCtx *fiber.Ctx) error {
	ctx := eCtx.UserContext()

	span := trace.SpanFromContext(ctx)

	instanceID, err := ExtractInstanceIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	images, err := s.docker.GetImages(ctx, instanceID)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}

	imagesDto := make([]form.ImageSchema, len(images))
	for index, imageIt := range images {
		imagesDto[index] = form.ImageFromSummary(imageIt)
	}

	return eCtx.Status(fiber.StatusOK).JSON(imagesDto)
}

// AddImage
// @Summary Add docker image
// @Description Pulls the given image tag from the configured registry and returns 200 when the pull completes. Missing tag or malformed JSON yields 400; a registry, authentication or manifest error from the daemon yields 500.
// @ID add-image
// @Tags images
// @Accept  json
// @Produce json
// @Param instance_id path string true "Docker instance id" example(main)
// @Param jsonQuery body form.AddImageForm true "Image tag to pull"
// @Success 200 {object} form.Success "Ok"
// @Failure	400 {object} form.BadRequestError "Bad Request error"
// @Failure	500 {object} form.InternalServerError "Internal server error"
// @Router /api/v1/instances/{instance_id}/images/add [post]
func (s *Server) AddImage(eCtx *fiber.Ctx) error {
	ctx := eCtx.UserContext()

	span := trace.SpanFromContext(ctx)

	instanceID, err := ExtractInstanceIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	imageForm, err := ExtractAddImageForm(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	span.SetAttributes(attribute.String("image_tag", imageForm.Tag))

	if err := s.docker.AddImage(ctx, instanceID, imageForm.Tag); err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}

	return eCtx.Status(fiber.StatusOK).JSON(form.SuccessResponse("image has been added"))
}

// GetContainers
// @Summary Load containers list
// @Description Lists all containers (running and stopped) on the selected docker daemon. Returns 400 when instance_id is missing and 500 when the daemon cannot be reached.
// @ID get-containers
// @Tags containers
// @Produce  json
// @Param instance_id path string true "Docker instance id" example(main)
// @Success 200 {object} []form.ContainerSchema "Loaded containers info"
// @Failure	400 {object} form.BadRequestError "Missing or invalid path parameter"
// @Failure	500 {object} form.InternalServerError "Internal server error"
// @Router /api/v1/instances/{instance_id}/containers [get]
func (s *Server) GetContainers(eCtx *fiber.Ctx) error {
	ctx := eCtx.UserContext()

	span := trace.SpanFromContext(ctx)

	instanceID, err := ExtractInstanceIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	containers, err := s.docker.GetContainers(ctx, instanceID)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}

	containersDto := make([]form.ContainerSchema, len(containers))
	for index, container := range containers {
		containersDto[index] = form.ContainerFromInfo(container)
	}

	return eCtx.Status(fiber.StatusOK).JSON(containersDto)
}

// RestartContainer
// @Summary Restart container
// @Description Restarts the container by id on the selected docker daemon. Missing path params yield 400; an unknown container or daemon error yields 500.
// @ID restart-container
// @Tags containers
// @Accept  json
// @Produce json
// @Param instance_id path string true "Docker instance id" example(main)
// @Param container_id path string true "Container ID to restart" example(3f2a1b)
// @Success 200 {object} form.Success "Ok"
// @Failure	400 {object} form.BadRequestError "Bad Request error"
// @Failure	500 {object} form.InternalServerError "Internal server error"
// @Router /api/v1/instances/{instance_id}/containers/{container_id}/restart [post]
func (s *Server) RestartContainer(eCtx *fiber.Ctx) error {
	ctx := eCtx.UserContext()

	span := trace.SpanFromContext(ctx)

	instanceID, err := ExtractInstanceIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	containerID, err := ExtractContainerIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	span.SetAttributes(attribute.String("container_id", containerID))

	if err := s.docker.RestartContainer(ctx, instanceID, containerID); err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}

	return eCtx.Status(fiber.StatusOK).JSON(form.SuccessResponse("container has been restarted"))
}

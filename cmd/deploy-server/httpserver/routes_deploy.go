package httpserver

import (
	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"drone-deploy/cmd/deploy-server/httpserver/form"
)

func (s *Server) CreateDeployGroup(group fiber.Router) {
	group.Post("/release", s.ReleaseDeploy)
}

// ReleaseDeploy
// @Summary Release deploy new docker image
// @Description Pulls the new image and rolls every container of the compose service over to it serially (remove, recreate, start, health-check). If any step fails, the service is rolled back to the previous image. Response semantics: 200 when the new image is fully rolled out; 200 also when the rollout failed but the rollback succeeded (the service runs the previous image again); 200 when the service matches zero containers and the pull succeeded (nothing to do); 500 when the container lookup fails or both rollout and rollback fail. service and image are required (400 otherwise).
// @ID release-deploy
// @Tags deploy
// @Accept  json
// @Produce json
// @Param instance_id path string true "Docker instance id" example(main)
// @Param jsonQuery body form.DeployForm true "Deploy params"
// @Success 200 {object} form.Success "Ok"
// @Failure	400 {object} form.BadRequestError "Bad Request error"
// @Failure	500 {object} form.InternalServerError "Internal server error"
// @Router /api/v1/instances/{instance_id}/release [post]
func (s *Server) ReleaseDeploy(eCtx *fiber.Ctx) error {
	ctx := eCtx.UserContext()

	// TODO: need to use queue
	span := trace.SpanFromContext(ctx)

	deployForm, err := ExtractDeployForm(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	span.SetAttributes(
		attribute.String("project", deployForm.Project),
		attribute.String("service", deployForm.Service),
		attribute.String("container", deployForm.Container),
		attribute.String("image", deployForm.Image),
	)

	instanceID, err := ExtractInstanceIDParameter(eCtx)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusBadRequest).SendString(err.Error())
	}

	span.SetAttributes(attribute.String("instance_id", instanceID))

	deployParams := deployForm.ToDeployParams()
	if err := s.deploy.ReleaseDeploy(ctx, instanceID, deployParams); err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return eCtx.Status(fiber.StatusInternalServerError).SendString(err.Error())
	}

	return eCtx.Status(fiber.StatusOK).JSON(form.SuccessResponse("release deploy has been finished"))
}

package delete_environment

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type DeleteEnvironmentApiHandler struct {
	useCase *DeleteEnvironmentUseCase
}

func NewDeleteEnvironmentApiHandler(useCase *DeleteEnvironmentUseCase) *DeleteEnvironmentApiHandler {
	return &DeleteEnvironmentApiHandler{useCase: useCase}
}

func (this *DeleteEnvironmentApiHandler) ShowDeletion(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Query(environmentIDParam))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidIDMessage)
	}

	output := this.useCase.FindDeletion(ctx.Context(), DeleteEnvironmentInput{ID: environmentID})
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowEnvironmentDeletionResponseBody(output))
}

func (this *DeleteEnvironmentApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &DeleteEnvironmentRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.ID <= 0 {
		return respond.Problem(ctx, fiber.StatusBadRequest, DeleteEnvironmentInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), DeleteEnvironmentInput{ID: requestBody.ID})
	switch output.Status {
	case EnvironmentNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	case EnvironmentInUse:
		return ctx.Status(fiber.StatusConflict).JSON(toEnvironmentInUseResponseBody(output))
	}

	return ctx.Status(fiber.StatusOK).JSON(DeleteEnvironmentResponseBody{Message: EnvironmentDeletedMessage})
}

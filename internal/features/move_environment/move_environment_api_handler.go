package move_environment

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type MoveEnvironmentApiHandler struct {
	useCase *MoveEnvironmentUseCase
}

func NewMoveEnvironmentApiHandler(useCase *MoveEnvironmentUseCase) *MoveEnvironmentApiHandler {
	return &MoveEnvironmentApiHandler{useCase: useCase}
}

func (this *MoveEnvironmentApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &MoveEnvironmentRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, MoveEnvironmentInvalidInputMessage)
	}

	direction, ok := directions[requestBody.Direction]
	if requestBody.ID <= 0 || !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, MoveEnvironmentInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), MoveEnvironmentInput{ID: requestBody.ID, Direction: direction})
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(MoveEnvironmentResponseBody{Message: EnvironmentMovedMessage})
}

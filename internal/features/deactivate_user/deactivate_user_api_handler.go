package deactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type DeactivateUserApiHandler struct {
	useCase *DeactivateUserUseCase
}

func NewDeactivateUserApiHandler(useCase *DeactivateUserUseCase) *DeactivateUserApiHandler {
	return &DeactivateUserApiHandler{useCase: useCase}
}

func (this *DeactivateUserApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &DeactivateUserRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UUID(requestBody.UUID) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, DeactivateUserInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), DeactivateUserInput{UserUUID: requestBody.UUID})
	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	case UserAlreadyDeactivated:
		return respond.Problem(ctx, fiber.StatusConflict, UserAlreadyDeactivatedMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(DeactivateUserResponseBody{Message: UserDeactivatedMessage})
}

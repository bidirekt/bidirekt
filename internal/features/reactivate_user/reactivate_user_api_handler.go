package reactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ReactivateUserApiHandler struct {
	useCase *ReactivateUserUseCase
}

func NewReactivateUserApiHandler(useCase *ReactivateUserUseCase) *ReactivateUserApiHandler {
	return &ReactivateUserApiHandler{useCase: useCase}
}

func (this *ReactivateUserApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &ReactivateUserRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UUID(requestBody.UUID) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, ReactivateUserInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ReactivateUserInput{UserUUID: requestBody.UUID})
	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	case UserAlreadyActive:
		return respond.Problem(ctx, fiber.StatusConflict, UserAlreadyActiveMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(ReactivateUserResponseBody{Message: UserReactivatedApiMessage})
}

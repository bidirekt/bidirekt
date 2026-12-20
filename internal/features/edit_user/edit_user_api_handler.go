package edit_user

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type EditUserApiHandler struct {
	useCase *EditUserUseCase
}

func NewEditUserApiHandler(useCase *EditUserUseCase) *EditUserApiHandler {
	return &EditUserApiHandler{useCase: useCase}
}

func (this *EditUserApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &EditUserRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UUID(requestBody.UUID) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, EditUserInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), EditUserInput{
		UserUUID:   requestBody.UUID,
		Email:      requestBody.Email,
		Permission: requestBody.Permission,
	})

	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	case EmailInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, EmailInvalidMessage)
	case PermissionInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PermissionInvalidMessage)
	case EmailAlreadyInUse:
		return respond.Problem(ctx, fiber.StatusConflict, EmailAlreadyInUseMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(EditUserResponseBody{Message: UserEditedMessage})
}

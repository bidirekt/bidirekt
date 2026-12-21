package set_initial_password

import (
	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type SetInitialPasswordApiHandler struct {
	useCase *SetInitialPasswordUseCase
}

func NewSetInitialPasswordApiHandler(useCase *SetInitialPasswordUseCase) *SetInitialPasswordApiHandler {
	return &SetInitialPasswordApiHandler{useCase: useCase}
}

func (this *SetInitialPasswordApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SetInitialPasswordRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, SetInitialPasswordInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), SetInitialPasswordInput{
		Email:    accounts.PrincipalFrom(ctx).Email,
		Password: requestBody.Password,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case AdminNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, AdminNotFoundMessage)
	case PasswordAlreadySet:
		return respond.Problem(ctx, fiber.StatusConflict, PasswordAlreadySetMessage)
	case PasswordInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PasswordInvalidMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(PasswordSetResponseBody{Message: PasswordSetMessage, Email: output.Email})
}

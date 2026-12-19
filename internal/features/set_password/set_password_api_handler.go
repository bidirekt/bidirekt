package set_password

import (
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type SetPasswordApiHandler struct {
	useCase *SetPasswordUseCase
}

func NewSetPasswordApiHandler(useCase *SetPasswordUseCase) *SetPasswordApiHandler {
	return &SetPasswordApiHandler{useCase: useCase}
}

func (this *SetPasswordApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SetPasswordRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.Token == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, SetPasswordInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), SetPasswordInput{Token: requestBody.Token, Password: requestBody.Password})
	if err != nil {
		return err
	}

	switch output.Status {
	case LinkInvalid:
		return RespondLinkInvalid(ctx)
	case PasswordInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PasswordInvalidMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(PasswordSetResponseBody{Message: PasswordSetMessage, Email: output.Email})
}

func RespondLinkInvalid(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusGone, LinkInvalidMessage)
}

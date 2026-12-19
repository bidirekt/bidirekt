package setup_admin

import (
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type SetupAdminApiHandler struct {
	useCase *SetupAdminUseCase
}

func NewSetupAdminApiHandler(useCase *SetupAdminUseCase) *SetupAdminApiHandler {
	return &SetupAdminApiHandler{useCase: useCase}
}

func (this *SetupAdminApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SetupAdminRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.UUID != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, SetupAdminInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), SetupAdminInput{Email: requestBody.Email, Password: requestBody.Password})
	if err != nil {
		return err
	}

	switch output.Status {
	case AlreadySetUp, SetUpConcurrently:
		return respond.NotFound(ctx)
	case EmailInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, EmailInvalidMessage)
	case PasswordInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PasswordInvalidMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(AdminCreatedResponseBody{
		Message: AdminCreatedMessage,
		User: UserBody{
			UUID:       output.User.UUID,
			Email:      output.User.Email,
			Permission: output.User.Permission,
			State:      output.User.State(),
		},
	})
}

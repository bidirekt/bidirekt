package update_profile

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type UpdateProfileApiHandler struct {
	useCase *UpdateProfileUseCase
}

func NewUpdateProfileApiHandler(useCase *UpdateProfileUseCase) *UpdateProfileApiHandler {
	return &UpdateProfileApiHandler{useCase: useCase}
}

func (this *UpdateProfileApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &UpdateProfileRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.CurrentPassword == "" || requestBody.NewPassword == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, UpdateProfileInvalidInputMessage)
	}

	principal, _ := access.PrincipalFrom(ctx)
	session, _ := access.SessionFrom(ctx)
	output, err := this.useCase.Execute(ctx.Context(), UpdateProfileInput{
		UserID:            principal.UserID,
		KeptSessionIDHash: session.IDHash,
		CurrentPassword:   requestBody.CurrentPassword,
		NewPassword:       requestBody.NewPassword,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case CurrentPasswordWrong:
		return respond.Problem(ctx, fiber.StatusBadRequest, CurrentPasswordWrongMessage)
	case PasswordInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PasswordInvalidMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(UpdateProfileResponseBody{Message: PasswordChangedMessage})
}

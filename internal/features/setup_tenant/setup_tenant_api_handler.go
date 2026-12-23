package setup_tenant

import (
	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type SetupTenantApiHandler struct {
	useCase *SetupTenantUseCase
}

func NewSetupTenantApiHandler(useCase *SetupTenantUseCase) *SetupTenantApiHandler {
	return &SetupTenantApiHandler{useCase: useCase}
}

func (this *SetupTenantApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SetupTenantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, SetupTenantInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), SetupTenantInput{
		TenantID: accounts.PrincipalFrom(ctx).Tenant,
		Email:    requestBody.Email,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case EmailInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, EmailInvalidMessage)
	case AnotherAdminExists:
		return respond.Problem(ctx, fiber.StatusConflict, AnotherAdminExistsMessage)
	case EmailTakenByAnotherUser:
		return respond.Problem(ctx, fiber.StatusConflict, EmailTakenByAnotherUserMessage)
	case AdminAlreadyCreated:
		return ctx.Status(fiber.StatusOK).JSON(toAdminResponseBody(AdminAlreadyCreatedMessage, output.User))
	}

	return ctx.Status(fiber.StatusCreated).JSON(toAdminResponseBody(AdminCreatedMessage, output.User))
}

package revoke_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type RevokeAPIKeyApiHandler struct {
	useCase *RevokeAPIKeyUseCase
}

func NewRevokeAPIKeyApiHandler(useCase *RevokeAPIKeyUseCase) *RevokeAPIKeyApiHandler {
	return &RevokeAPIKeyApiHandler{useCase: useCase}
}

func (this *RevokeAPIKeyApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &RevokeAPIKeyRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.ID <= 0 {
		return respond.Problem(ctx, fiber.StatusBadRequest, RevokeAPIKeyInvalidInputMessage)
	}

	principal, _ := access.PrincipalFrom(ctx)
	output := this.useCase.Execute(ctx.Context(), RevokeAPIKeyInput{APIKeyID: requestBody.ID, UserID: principal.UserID})
	if output.Status == APIKeyNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, APIKeyNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(RevokeAPIKeyResponseBody{Message: APIKeyRevokedMessage})
}

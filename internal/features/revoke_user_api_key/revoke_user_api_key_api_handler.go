package revoke_user_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type RevokeUserAPIKeyApiHandler struct {
	useCase *RevokeUserAPIKeyUseCase
}

func NewRevokeUserAPIKeyApiHandler(useCase *RevokeUserAPIKeyUseCase) *RevokeUserAPIKeyApiHandler {
	return &RevokeUserAPIKeyApiHandler{useCase: useCase}
}

func (this *RevokeUserAPIKeyApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &RevokeUserAPIKeyRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UUID(requestBody.UUID) != nil || requestBody.KeyID <= 0 {
		return respond.Problem(ctx, fiber.StatusBadRequest, RevokeUserAPIKeyInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), RevokeUserAPIKeyInput{UserUUID: requestBody.UUID, APIKeyID: requestBody.KeyID})
	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	case APIKeyNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, APIKeyNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(RevokeUserAPIKeyResponseBody{Message: APIKeyRevokedMessage})
}

package create_api_key

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type CreateAPIKeyApiHandler struct {
	useCase *CreateAPIKeyUseCase
}

func NewCreateAPIKeyApiHandler(useCase *CreateAPIKeyUseCase) *CreateAPIKeyApiHandler {
	return &CreateAPIKeyApiHandler{useCase: useCase}
}

func (this *CreateAPIKeyApiHandler) Handle(ctx fiber.Ctx) error {
	if _, signedIn := access.SessionFrom(ctx); !signedIn || !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &CreateAPIKeyRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, CreateAPIKeyInvalidInputMessage)
	}

	expiration := neverExpires
	if requestBody.ExpiresInDays != nil {
		expiration = strconv.Itoa(*requestBody.ExpiresInDays)
	}

	principal, _ := access.PrincipalFrom(ctx)
	output, err := this.useCase.Execute(ctx.Context(), CreateAPIKeyInput{
		Tenant:          tenant.From(ctx.Context()),
		UserID:          principal.UserID,
		OwnerPermission: principal.Permission,
		Name:            requestBody.Name,
		Permission:      requestBody.Permission,
		Expiration:      expiration,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case NameMissing:
		return respond.Problem(ctx, fiber.StatusBadRequest, NameMissingMessage)
	case NameTooLong:
		return respond.Problem(ctx, fiber.StatusBadRequest, NameTooLongMessage)
	case PermissionInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PermissionInvalidMessage)
	case PermissionAboveOwn:
		return respond.Problem(ctx, fiber.StatusBadRequest, PermissionAboveOwnMessage)
	case ExpirationInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, ApiExpirationInvalidMessage)
	case OwnerRefused:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(CreateAPIKeyResponseBody{
		Message: APIKeyCreatedMessage,
		Key:     output.Key,
		APIKey: APIKeyBody{
			ID:            output.APIKey.ID,
			Name:          output.APIKey.Name,
			DisplayPrefix: output.APIKey.DisplayPrefix,
			Permission:    output.APIKey.Permission,
			CreatedAt:     output.APIKey.CreatedAt,
			ExpiresAt:     output.APIKey.ExpiresAt,
		},
	})
}

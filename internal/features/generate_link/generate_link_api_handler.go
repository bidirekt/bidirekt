package generate_link

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type GenerateLinkApiHandler struct {
	useCase *GenerateLinkUseCase
}

func NewGenerateLinkApiHandler(useCase *GenerateLinkUseCase) *GenerateLinkApiHandler {
	return &GenerateLinkApiHandler{useCase: useCase}
}

func (this *GenerateLinkApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &GenerateLinkRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UUID(requestBody.UUID) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, GenerateLinkInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), GenerateLinkInput{UserUUID: requestBody.UUID})
	if err != nil {
		return err
	}

	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case UserDeactivated:
		return respond.Problem(ctx, fiber.StatusConflict, UserDeactivatedMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(GenerateLinkResponseBody{
		Message:          LinkGeneratedMessage,
		Email:            output.Email,
		Purpose:          output.Purpose,
		Link:             output.Link,
		ExpiresAt:        output.ExpiresAt,
		ReplacedOpenLink: output.ReplacedOpenLink,
	})
}

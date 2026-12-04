package create_environment

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type CreateEnvironmentApiHandler struct {
	useCase *CreateEnvironmentUseCase
}

func NewCreateEnvironmentApiHandler(useCase *CreateEnvironmentUseCase) *CreateEnvironmentApiHandler {
	return &CreateEnvironmentApiHandler{useCase: useCase}
}

func (this *CreateEnvironmentApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return this.respondForbidden(ctx)
	}

	requestBody := &CreateEnvironmentRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return this.respondInvalidInput(ctx)
	}

	if validations.UnpaddedValue(requestBody.Environment) != nil {
		return this.respondInvalidInput(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), CreateEnvironmentInput{
		Environment: requestBody.Environment,
		After:       requestBody.After,
	})

	switch output.Status {
	case EnvironmentAlreadyExists:
		return this.respondAlreadyExists(ctx)
	case EnvironmentAfterNotFound:
		return this.respondAfterNotFound(ctx, requestBody.After)
	}

	return ctx.Status(fiber.StatusOK).JSON(CreateEnvironmentResponseBody{
		Message: EnvironmentCreatedMessage,
	})
}

func (this *CreateEnvironmentApiHandler) respondForbidden(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusForbidden).JSON(CreateEnvironmentResponseBody{
		Message: access.ForbiddenMessage,
	})
}

func (this *CreateEnvironmentApiHandler) respondInvalidInput(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(CreateEnvironmentResponseBody{
		Message: EnvironmentInvalidInputMessage,
	})
}

func (this *CreateEnvironmentApiHandler) respondAfterNotFound(ctx fiber.Ctx, after string) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(CreateEnvironmentResponseBody{
		Message: environmentNotFoundMessage(after),
	})
}

func (this *CreateEnvironmentApiHandler) respondAlreadyExists(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(CreateEnvironmentResponseBody{
		Message: EnvironmentAlreadyExistsMessage,
	})
}

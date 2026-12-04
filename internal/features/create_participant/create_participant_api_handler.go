package create_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type CreateParticipantApiHandler struct {
	useCase *CreateParticipantUseCase
}

func NewCreateParticipantApiHandler(useCase *CreateParticipantUseCase) *CreateParticipantApiHandler {
	return &CreateParticipantApiHandler{useCase: useCase}
}

func (this *CreateParticipantApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return this.respondForbidden(ctx)
	}

	requestBody := &CreateParticipantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return this.respondInvalidInput(ctx)
	}

	if requestBody.Participant == "" {
		return this.respondInvalidInput(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), CreateParticipantInput{
		Participant: requestBody.Participant,
	})

	switch output.Status {
	case ParticipantNameInvalid:
		return this.respondInvalidName(ctx, output.Message)
	case ParticipantAlreadyExists:
		return this.respondAlreadyExists(ctx)
	case ParticipantNameReserved:
		return this.respondReserved(ctx, output.Message)
	}

	return ctx.Status(fiber.StatusOK).JSON(CreateParticipantResponseBody{
		Message: ParticipantCreatedMessage,
	})
}

func (this *CreateParticipantApiHandler) respondForbidden(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusForbidden).JSON(CreateParticipantResponseBody{
		Message: access.ForbiddenMessage,
	})
}

func (this *CreateParticipantApiHandler) respondInvalidInput(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(CreateParticipantResponseBody{
		Message: ParticipantInvalidInputMessage,
	})
}

func (this *CreateParticipantApiHandler) respondInvalidName(ctx fiber.Ctx, message string) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(CreateParticipantResponseBody{
		Message: message,
	})
}

func (this *CreateParticipantApiHandler) respondAlreadyExists(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(CreateParticipantResponseBody{
		Message: ParticipantAlreadyExistsMessage,
	})
}

func (this *CreateParticipantApiHandler) respondReserved(ctx fiber.Ctx, message string) error {
	return ctx.Status(fiber.StatusConflict).JSON(CreateParticipantResponseBody{
		Message: message,
	})
}

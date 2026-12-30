package rename_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type RenameParticipantApiHandler struct {
	useCase *RenameParticipantUseCase
}

func NewRenameParticipantApiHandler(useCase *RenameParticipantUseCase) *RenameParticipantApiHandler {
	return &RenameParticipantApiHandler{useCase: useCase}
}

func (this *RenameParticipantApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &RenameParticipantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.ParticipantName(requestBody.Participant) != nil || requestBody.NewName == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, RenameParticipantInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), RenameParticipantInput{Participant: requestBody.Participant, NewName: requestBody.NewName})
	switch output.Status {
	case ParticipantRenamed:
		return ctx.Status(fiber.StatusOK).JSON(RenameParticipantResponseBody{Message: ParticipantRenamedMessage})
	case ParticipantNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	case ParticipantAlreadyPublished:
		return respond.Problem(ctx, fiber.StatusConflict, ParticipantAlreadyPublishedMessage)
	}

	return respond.Problem(ctx, newNameRefusedStatus(output.Status), newNameRefusedMessage(output))
}

func newNameRefusedStatus(status RenameParticipantStatus) int {
	if status == NewNameInvalid || status == NewNameIsCurrent {
		return fiber.StatusBadRequest
	}

	return fiber.StatusConflict
}

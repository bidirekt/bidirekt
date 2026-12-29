package delete_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type DeleteParticipantApiHandler struct {
	useCase *DeleteParticipantUseCase
}

func NewDeleteParticipantApiHandler(useCase *DeleteParticipantUseCase) *DeleteParticipantApiHandler {
	return &DeleteParticipantApiHandler{useCase: useCase}
}

func (this *DeleteParticipantApiHandler) ShowDeletion(ctx fiber.Ctx) error {
	if !isSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(participantParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	output := this.useCase.FindDeletion(ctx.Context(), DeleteParticipantInput{Participant: name})
	if output.Status == ParticipantNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowParticipantDeletionResponseBody(output))
}

func (this *DeleteParticipantApiHandler) Handle(ctx fiber.Ctx) error {
	if !isSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &DeleteParticipantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.ParticipantName(requestBody.Participant) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, DeleteParticipantInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), DeleteParticipantInput{Participant: requestBody.Participant})
	switch output.Status {
	case ParticipantNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	case ParticipantInUse:
		return ctx.Status(fiber.StatusConflict).JSON(toParticipantInUseResponseBody(output))
	}

	return ctx.Status(fiber.StatusOK).JSON(DeleteParticipantResponseBody{Message: ParticipantDeletedMessage})
}

// An API key has no session, so it never deletes a participant, whatever its permission.
func isSignedInAdmin(ctx fiber.Ctx) bool {
	_, signedIn := access.SessionFrom(ctx)

	return signedIn && access.IsAdmin(ctx)
}

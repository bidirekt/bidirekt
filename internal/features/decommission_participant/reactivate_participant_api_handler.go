package decommission_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ReactivateParticipantApiHandler struct {
	useCase *ReactivateParticipantUseCase
}

func NewReactivateParticipantApiHandler(useCase *ReactivateParticipantUseCase) *ReactivateParticipantApiHandler {
	return &ReactivateParticipantApiHandler{useCase: useCase}
}

func (this *ReactivateParticipantApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &ReactivateParticipantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.ParticipantName(requestBody.Participant) != nil || requestBody.DecommissionID <= 0 {
		return respond.Problem(ctx, fiber.StatusBadRequest, ReactivateParticipantInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ReactivateParticipantInput{Participant: requestBody.Participant, DecommissionID: requestBody.DecommissionID})
	switch output.Status {
	case ReactivationParticipantNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	case DecommissionNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, DecommissionNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(ReactivateParticipantResponseBody{Message: ParticipantReactivatedMessage})
}

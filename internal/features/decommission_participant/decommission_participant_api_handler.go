package decommission_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type DecommissionParticipantApiHandler struct {
	useCase *DecommissionParticipantUseCase
}

func NewDecommissionParticipantApiHandler(useCase *DecommissionParticipantUseCase) *DecommissionParticipantApiHandler {
	return &DecommissionParticipantApiHandler{useCase: useCase}
}

func (this *DecommissionParticipantApiHandler) ShowDecommission(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(participantParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Query(environmentIDQuery))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidEnvironmentIDMessage)
	}

	output := this.useCase.FindDecommission(ctx.Context(), DecommissionParticipantInput{Participant: name, EnvironmentID: environmentID})
	if output.Status != DecommissionPossible {
		return respondDecommissionRefused(ctx, output.Status)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowParticipantDecommissionResponseBody(output))
}

func (this *DecommissionParticipantApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &DecommissionParticipantRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.ParticipantName(requestBody.Participant) != nil || requestBody.EnvironmentID <= 0 {
		return respond.Problem(ctx, fiber.StatusBadRequest, DecommissionParticipantInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), DecommissionParticipantInput{Participant: requestBody.Participant, EnvironmentID: requestBody.EnvironmentID})
	if output.Status != ParticipantDecommissioned {
		return respondDecommissionRefused(ctx, output.Status)
	}

	return ctx.Status(fiber.StatusOK).JSON(DecommissionParticipantResponseBody{Message: ParticipantDecommissionedMessage})
}

func respondDecommissionRefused(ctx fiber.Ctx, status DecommissionParticipantStatus) error {
	switch status {
	case ParticipantNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	case EnvironmentNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	case ParticipantNeverRan:
		return respond.Problem(ctx, fiber.StatusConflict, ParticipantNeverRanMessage)
	}

	return respond.Problem(ctx, fiber.StatusConflict, ParticipantAlreadyDecommissionedMessage)
}

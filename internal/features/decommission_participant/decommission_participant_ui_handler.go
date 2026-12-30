package decommission_participant

import (
	"embed"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/participantusage"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed decommission_participant.html reactivate_participant.html
var pageFiles embed.FS

type DecommissionParticipantUiHandler struct {
	useCase       *DecommissionParticipantUseCase
	sessionKeeper *sessions.Keeper
}

func NewDecommissionParticipantUiHandler(useCase *DecommissionParticipantUseCase, sessionKeeper *sessions.Keeper) *DecommissionParticipantUiHandler {
	return &DecommissionParticipantUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *DecommissionParticipantUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedDecommission(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindDecommission(ctx.Context(), input)
	if output.Status != DecommissionPossible {
		return renderDecommissionRefused(ctx, input, output.Status)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, decommissionParticipantTemplate, toDecommissionParticipantPage(output), participantusage.Templates)
}

func (this *DecommissionParticipantUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedDecommission(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status != ParticipantDecommissioned {
		return renderDecommissionRefused(ctx, input, output.Status)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, ParticipantDecommissionedMessage+": "+input.Participant)

	return pages.Redirect(ctx, pages.ParticipantURL(input.Participant))
}

func requestedDecommission(ctx fiber.Ctx) (input DecommissionParticipantInput, ok bool) {
	name := ctx.Params(participantNameParam)
	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(idParam))

	return DecommissionParticipantInput{Participant: name, EnvironmentID: environmentID}, ok && validations.ParticipantName(name) == nil
}

func renderDecommissionRefused(ctx fiber.Ctx, input DecommissionParticipantInput, status DecommissionParticipantStatus) error {
	backToParticipant := pages.BackLink{URL: pages.ParticipantURL(input.Participant), Label: "Back to " + input.Participant}

	switch status {
	case ParticipantNotFound:
		return respondNoParticipantNamed(ctx, input.Participant)
	case EnvironmentNotFound:
		return respond.Missing(ctx, "No environment with ID "+strconv.FormatInt(input.EnvironmentID, 10), backToParticipant)
	case ParticipantNeverRan:
		return pages.RenderErrorWithBack(ctx, fiber.StatusConflict, ParticipantNeverRanMessage, backToParticipant)
	}

	return pages.RenderErrorWithBack(ctx, fiber.StatusConflict, ParticipantAlreadyDecommissionedMessage, backToParticipant)
}

func respondNoParticipantNamed(ctx fiber.Ctx, name string) error {
	return respond.Missing(ctx, "No participant named "+name, pages.BackLink{URL: participantsPath, Label: "Back to participants"})
}

package decommission_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ReactivateParticipantUiHandler struct {
	useCase       *ReactivateParticipantUseCase
	sessionKeeper *sessions.Keeper
}

func NewReactivateParticipantUiHandler(useCase *ReactivateParticipantUseCase, sessionKeeper *sessions.Keeper) *ReactivateParticipantUiHandler {
	return &ReactivateParticipantUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *ReactivateParticipantUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedReactivation(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindReactivation(ctx.Context(), input)
	if output.Status != ReactivationPossible {
		return renderReactivationRefused(ctx, input, output.Status)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, reactivateParticipantTemplate, toReactivateParticipantPage(input, output))
}

func (this *ReactivateParticipantUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedReactivation(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status != ParticipantReactivated {
		return renderReactivationRefused(ctx, input, output.Status)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, ParticipantReactivatedMessage+": "+input.Participant)

	return pages.Redirect(ctx, pages.ParticipantURL(input.Participant))
}

func requestedReactivation(ctx fiber.Ctx) (input ReactivateParticipantInput, ok bool) {
	name := ctx.Params(participantNameParam)
	decommissionID, ok := pages.ParsePositiveInteger(ctx.Params(idParam))

	return ReactivateParticipantInput{Participant: name, DecommissionID: decommissionID}, ok && validations.ParticipantName(name) == nil
}

func renderReactivationRefused(ctx fiber.Ctx, input ReactivateParticipantInput, status ReactivateParticipantStatus) error {
	if status == ReactivationParticipantNotFound {
		return respondNoParticipantNamed(ctx, input.Participant)
	}

	return respond.Missing(ctx, DecommissionNotFoundMessage, pages.BackLink{URL: pages.ParticipantURL(input.Participant), Label: "Back to " + input.Participant})
}

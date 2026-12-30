package delete_participant

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/participantusage"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed delete_participant.html
var pageFiles embed.FS

type DeleteParticipantUiHandler struct {
	useCase       *DeleteParticipantUseCase
	sessionKeeper *sessions.Keeper
}

func NewDeleteParticipantUiHandler(useCase *DeleteParticipantUseCase, sessionKeeper *sessions.Keeper) *DeleteParticipantUiHandler {
	return &DeleteParticipantUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *DeleteParticipantUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	name := ctx.Params(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindDeletion(ctx.Context(), DeleteParticipantInput{Participant: name})
	if output.Status == ParticipantNotFound {
		return respondParticipantNotFound(ctx, name)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, deleteParticipantTemplate, toDeleteParticipantPage(output), participantusage.Templates)
}

func (this *DeleteParticipantUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	name := ctx.Params(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.NotFound(ctx)
	}

	if typedName := ctx.FormValue(typedNameFormField); typedName != name {
		return this.refuseTypedName(ctx, name, typedName)
	}

	output := this.useCase.Execute(ctx.Context(), DeleteParticipantInput{Participant: name})
	switch output.Status {
	case ParticipantNotFound:
		return respondParticipantNotFound(ctx, name)
	case ParticipantInUse:
		return respondParticipantInUse(ctx, output)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, ParticipantDeletedMessage+": "+output.Header.Participant.Name)

	return pages.Redirect(ctx, participantsPath)
}

func (this *DeleteParticipantUiHandler) refuseTypedName(ctx fiber.Ctx, name, typedName string) error {
	output := this.useCase.FindDeletion(ctx.Context(), DeleteParticipantInput{Participant: name})
	switch output.Status {
	case ParticipantNotFound:
		return respondParticipantNotFound(ctx, name)
	case ParticipantInUse:
		return respondParticipantInUse(ctx, output)
	}

	page := toDeleteParticipantPage(output)
	page.TypedName = typedName
	page.NameError = typeNameToConfirmMessage(name)

	return pages.Render(ctx, fiber.StatusBadRequest, pageFiles, deleteParticipantTemplate, page, participantusage.Templates)
}

func respondParticipantInUse(ctx fiber.Ctx, output DeleteParticipantOutput) error {
	return pages.Render(ctx, fiber.StatusConflict, pageFiles, deleteParticipantTemplate, toDeleteParticipantPage(output), participantusage.Templates)
}

func respondParticipantNotFound(ctx fiber.Ctx, name string) error {
	return respond.Missing(ctx, "No participant named "+name, pages.BackLink{URL: participantsPath, Label: "Back to participants"})
}

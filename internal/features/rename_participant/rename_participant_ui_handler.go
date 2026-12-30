package rename_participant

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed rename_participant.html confirm_participant_rename.html
var pageFiles embed.FS

type RenameParticipantUiHandler struct {
	useCase       *RenameParticipantUseCase
	sessionKeeper *sessions.Keeper
}

func NewRenameParticipantUiHandler(useCase *RenameParticipantUseCase, sessionKeeper *sessions.Keeper) *RenameParticipantUiHandler {
	return &RenameParticipantUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *RenameParticipantUiHandler) ShowForm(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input := RenameParticipantInput{Participant: ctx.Params(participantNameParam)}
	if validations.ParticipantName(input.Participant) != nil {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindParticipant(ctx.Context(), input.Participant)
	if output.Status == ParticipantNotFound {
		return respondParticipantNotFound(ctx, input.Participant)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, renameParticipantTemplate, toRenameParticipantPage(input, output))
}

func (this *RenameParticipantUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input := requestedRename(ctx)
	if validations.ParticipantName(input.Participant) != nil {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindRename(ctx.Context(), input)
	if output.Status != RenamePossible {
		return renderRenameRefused(ctx, input, output)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, confirmParticipantRenameTemplate, toRenameParticipantPage(input, output))
}

func (this *RenameParticipantUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input := requestedRename(ctx)
	if validations.ParticipantName(input.Participant) != nil {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status != ParticipantRenamed {
		return renderRenameRefused(ctx, input, output)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, ParticipantRenamedMessage+": "+input.NewName)

	return pages.Redirect(ctx, pages.ParticipantURL(input.NewName))
}

func requestedRename(ctx fiber.Ctx) RenameParticipantInput {
	return RenameParticipantInput{Participant: ctx.Params(participantNameParam), NewName: ctx.FormValue(newNameFormField)}
}

// renderRenameRefused goes back to the first step, with the error at the field or, for one that published, no form.
func renderRenameRefused(ctx fiber.Ctx, input RenameParticipantInput, output RenameParticipantOutput) error {
	page := toRenameParticipantPage(input, output)

	switch output.Status {
	case ParticipantNotFound:
		return respondParticipantNotFound(ctx, input.Participant)
	case ParticipantAlreadyPublished:
		return pages.Render(ctx, fiber.StatusConflict, pageFiles, renameParticipantTemplate, page)
	}

	page.NameError = newNameRefusedMessage(output)

	return pages.Render(ctx, newNameRefusedStatus(output.Status), pageFiles, renameParticipantTemplate, page)
}

func respondParticipantNotFound(ctx fiber.Ctx, name string) error {
	return respond.Missing(ctx, "No participant named "+name, pages.BackLink{URL: participantsPath, Label: "Back to participants"})
}

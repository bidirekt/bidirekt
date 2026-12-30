package rename_environment

import (
	"embed"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/environmentusage"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed rename_environment.html confirm_environment_rename.html
var pageFiles embed.FS

type RenameEnvironmentUiHandler struct {
	useCase       *RenameEnvironmentUseCase
	sessionKeeper *sessions.Keeper
}

func NewRenameEnvironmentUiHandler(useCase *RenameEnvironmentUseCase, sessionKeeper *sessions.Keeper) *RenameEnvironmentUiHandler {
	return &RenameEnvironmentUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *RenameEnvironmentUiHandler) ShowForm(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindEnvironment(ctx.Context(), environmentID)
	if output.Status == EnvironmentNotFound {
		return respondEnvironmentNotFound(ctx, environmentID)
	}

	return renderFirstStep(ctx, fiber.StatusOK, toRenameEnvironmentPage("", output))
}

func (this *RenameEnvironmentUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedRename(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindRename(ctx.Context(), input)
	if output.Status != RenamePossible {
		return renderRenameRefused(ctx, input, output)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, confirmEnvironmentRenameTemplate, toRenameEnvironmentPage(input.NewName, output))
}

func (this *RenameEnvironmentUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	input, ok := requestedRename(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.RenameByID(ctx.Context(), input)
	if output.Status != EnvironmentRenamed {
		return renderRenameRefused(ctx, input, output)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, EnvironmentRenamedMessage+": "+input.NewName)

	return pages.Redirect(ctx, toEnvironmentURL(input.ID))
}

func requestedRename(ctx fiber.Ctx) (input RenameEnvironmentByIDInput, ok bool) {
	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))

	return RenameEnvironmentByIDInput{ID: environmentID, NewName: ctx.FormValue(newNameFormField)}, ok
}

// renderRenameRefused goes back to the first step, with the error at the field or, for one in use, no form.
func renderRenameRefused(ctx fiber.Ctx, input RenameEnvironmentByIDInput, output RenameEnvironmentOutput) error {
	if output.Status == EnvironmentNotFound {
		return respondEnvironmentNotFound(ctx, input.ID)
	}

	page := toRenameEnvironmentPage(input.NewName, output)
	if output.Status == EnvironmentInUse {
		return renderFirstStep(ctx, fiber.StatusConflict, page)
	}

	page.NameError = newNameRefusedMessage(output.Status)

	return renderFirstStep(ctx, newNameRefusedStatus(output.Status), page)
}

func renderFirstStep(ctx fiber.Ctx, status int, page RenameEnvironmentPage) error {
	return pages.Render(ctx, status, pageFiles, renameEnvironmentTemplate, page, environmentusage.Templates)
}

func respondEnvironmentNotFound(ctx fiber.Ctx, id int64) error {
	return respond.Missing(ctx, "No environment with ID "+strconv.FormatInt(id, 10), pages.BackLink{URL: environmentsPath, Label: "Back to environments"})
}

package delete_environment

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

//go:embed delete_environment.html
var pageFiles embed.FS

type DeleteEnvironmentUiHandler struct {
	useCase       *DeleteEnvironmentUseCase
	sessionKeeper *sessions.Keeper
}

func NewDeleteEnvironmentUiHandler(useCase *DeleteEnvironmentUseCase, sessionKeeper *sessions.Keeper) *DeleteEnvironmentUiHandler {
	return &DeleteEnvironmentUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *DeleteEnvironmentUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.FindDeletion(ctx.Context(), DeleteEnvironmentInput{ID: environmentID})
	if output.Status == EnvironmentNotFound {
		return respondEnvironmentNotFound(ctx, environmentID)
	}

	return renderDeletion(ctx, fiber.StatusOK, toDeleteEnvironmentPage(output))
}

func (this *DeleteEnvironmentUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	input := DeleteEnvironmentInput{ID: environmentID}
	output := this.useCase.FindDeletion(ctx.Context(), input)
	if output.Status == EnvironmentUnused {
		if typedName := ctx.FormValue(typedNameFormField); typedName != output.Header.Environment.Name {
			page := toDeleteEnvironmentPage(output)
			page.TypedName = typedName
			page.NameError = typeNameToConfirmMessage(page.Name)

			return renderDeletion(ctx, fiber.StatusBadRequest, page)
		}

		output = this.useCase.Execute(ctx.Context(), input)
	}

	switch output.Status {
	case EnvironmentNotFound:
		return respondEnvironmentNotFound(ctx, environmentID)
	case EnvironmentInUse:
		return renderDeletion(ctx, fiber.StatusConflict, toDeleteEnvironmentPage(output))
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, EnvironmentDeletedMessage+": "+output.Header.Environment.Name)

	return pages.Redirect(ctx, environmentsPath)
}

func renderDeletion(ctx fiber.Ctx, status int, page DeleteEnvironmentPage) error {
	return pages.Render(ctx, status, pageFiles, deleteEnvironmentTemplate, page, environmentusage.Templates)
}

func respondEnvironmentNotFound(ctx fiber.Ctx, id int64) error {
	return respond.Missing(ctx, "No environment with ID "+strconv.FormatInt(id, 10), pages.BackLink{URL: environmentsPath, Label: "Back to environments"})
}

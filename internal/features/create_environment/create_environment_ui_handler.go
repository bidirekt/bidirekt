package create_environment

import (
	"embed"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed create_environment.html
var pageFiles embed.FS

type CreateEnvironmentUiHandler struct {
	useCase       *CreateEnvironmentUseCase
	sessionKeeper *sessions.Keeper
}

func NewCreateEnvironmentUiHandler(useCase *CreateEnvironmentUseCase, sessionKeeper *sessions.Keeper) *CreateEnvironmentUiHandler {
	return &CreateEnvironmentUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *CreateEnvironmentUiHandler) ShowForm(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return this.respondForbidden(ctx)
	}

	page := CreateEnvironmentPage{Environments: this.useCase.ListEnvironmentNames(ctx.Context())}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, createEnvironmentTemplate, page)
}

func (this *CreateEnvironmentUiHandler) Create(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return this.respondForbidden(ctx)
	}

	page := CreateEnvironmentPage{Name: ctx.FormValue(nameFormField), After: ctx.FormValue(afterFormField)}
	if validations.UnpaddedValue(page.Name) != nil {
		return this.respondProblem(ctx, fiber.StatusBadRequest, page, nameFormField, EnvironmentInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), CreateEnvironmentInput{Environment: page.Name, After: page.After})

	switch output.Status {
	case EnvironmentAlreadyExists:
		return this.respondProblem(ctx, fiber.StatusConflict, page, nameFormField, EnvironmentAlreadyExistsMessage)
	case EnvironmentAfterNotFound:
		return this.respondProblem(ctx, fiber.StatusBadRequest, page, afterFormField, environmentNotFoundMessage(page.After))
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, EnvironmentCreatedMessage)
	return pages.Redirect(ctx, environmentPathPrefix+strconv.FormatInt(output.ID, 10))
}

func (this *CreateEnvironmentUiHandler) respondForbidden(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
}

func (this *CreateEnvironmentUiHandler) respondProblem(ctx fiber.Ctx, status int, page CreateEnvironmentPage, field, message string) error {
	page.Environments = this.useCase.ListEnvironmentNames(ctx.Context())
	page.Field = field
	page.Message = message
	return pages.Render(ctx, status, pageFiles, createEnvironmentTemplate, page)
}

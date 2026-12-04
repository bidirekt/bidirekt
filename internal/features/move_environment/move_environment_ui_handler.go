package move_environment

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type MoveEnvironmentUiHandler struct {
	useCase *MoveEnvironmentUseCase
}

func NewMoveEnvironmentUiHandler(useCase *MoveEnvironmentUseCase) *MoveEnvironmentUiHandler {
	return &MoveEnvironmentUiHandler{useCase: useCase}
}

func (this *MoveEnvironmentUiHandler) MoveUp(ctx fiber.Ctx) error {
	return this.move(ctx, MoveUp)
}

func (this *MoveEnvironmentUiHandler) MoveDown(ctx fiber.Ctx) error {
	return this.move(ctx, MoveDown)
}

func (this *MoveEnvironmentUiHandler) move(ctx fiber.Ctx, direction MoveEnvironmentDirection) error {
	if !access.Allows(ctx, model.PermissionWrite) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), MoveEnvironmentInput{ID: environmentID, Direction: direction})
	if output.Status == EnvironmentNotFound {
		return respond.NotFound(ctx)
	}

	return pages.Redirect(ctx, environmentsPathFor(pages.ReturnPage(ctx, pageParam)))
}

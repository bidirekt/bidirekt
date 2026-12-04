package list_activity

import (
	"embed"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed list_activity.html
var pageFiles embed.FS

type ListActivityUiHandler struct {
	useCase *ListActivityUseCase
}

func NewListActivityUiHandler(useCase *ListActivityUseCase) *ListActivityUiHandler {
	return &ListActivityUiHandler{useCase: useCase}
}

func (this *ListActivityUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	activityType, ok := pages.RequestedTab(ctx, typeParam, types)
	if !ok {
		return respond.NotFound(ctx)
	}

	environmentID, ok := pages.RequestedEnvironmentID(ctx, environmentParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	input := ListActivityInput{
		Type:          activityType,
		EnvironmentID: environmentID,
		Name:          string(ctx.Request().URI().QueryArgs().Peek(nameParam)),
		Page:          page,
	}
	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status == EnvironmentNotFound {
		return respond.NotFound(ctx)
	}

	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, listActivityTemplate, newListActivityPage(input, output, pager, time.Now()))
}

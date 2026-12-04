package show_compatibility

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_compatibility.html
var pageFiles embed.FS

type ShowCompatibilityUiHandler struct {
	useCase *ShowCompatibilityUseCase
}

func NewShowCompatibilityUiHandler(useCase *ShowCompatibilityUseCase) *ShowCompatibilityUiHandler {
	return &ShowCompatibilityUiHandler{useCase: useCase}
}

func (this *ShowCompatibilityUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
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

	query := ctx.Request().URI().QueryArgs()
	input := ShowCompatibilityInput{
		Tab:           tab,
		EnvironmentID: environmentID,
		Name:          string(query.Peek(nameParam)),
		Open:          string(query.Peek(openParam)),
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

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showCompatibilityTemplate, newShowCompatibilityPage(input, output, pager))
}

package list_environment_checks

import (
	"embed"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed list_environment_checks.html
var pageFiles embed.FS

type ListEnvironmentChecksUiHandler struct {
	useCase *ListEnvironmentChecksUseCase
}

func NewListEnvironmentChecksUiHandler(useCase *ListEnvironmentChecksUseCase) *ListEnvironmentChecksUiHandler {
	return &ListEnvironmentChecksUiHandler{useCase: useCase}
}

func (this *ListEnvironmentChecksUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Params(environmentIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
	if !ok {
		return respond.NotFound(ctx)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	input := ListEnvironmentChecksInput{
		EnvironmentID: environmentID,
		Tab:           tab,
		Name:          string(ctx.Request().URI().QueryArgs().Peek(nameParam)),
		Page:          page,
	}
	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status == EnvironmentNotFound {
		return respond.Missing(ctx, "No environment with ID "+strconv.FormatInt(environmentID, 10), pages.BackLink{URL: "/environments", Label: "Back to environments"})
	}

	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, listEnvironmentChecksTemplate, newListEnvironmentChecksPage(input, output, pager))
}

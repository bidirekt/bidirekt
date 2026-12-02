package show_compatibility

import (
	"embed"
	"slices"

	"github.com/bidirekt/broker/internal/components/access"
	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/components/respond"
	"github.com/bidirekt/broker/internal/model"
	"github.com/gofiber/fiber/v3"
	"github.com/guregu/null"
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

	tab, ok := requestedTab(ctx)
	if !ok {
		return respond.NotFound(ctx)
	}

	environmentID, ok := requestedEnvironmentID(ctx)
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

func requestedTab(ctx fiber.Ctx) (tab Tab, ok bool) {
	query := ctx.Request().URI().QueryArgs()
	if !query.Has(tabParam) {
		return TabAttention, true
	}

	tab = Tab(query.Peek(tabParam))

	return tab, slices.Contains(tabs, tab)
}

func requestedEnvironmentID(ctx fiber.Ctx) (environmentID null.Int, ok bool) {
	raw := string(ctx.Request().URI().QueryArgs().Peek(environmentParam))
	if raw == "" {
		return null.Int{}, true
	}

	id, ok := pages.ParsePositiveInteger(raw)

	return null.IntFrom(id), ok
}

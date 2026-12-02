package list_activity

import (
	"embed"
	"slices"
	"time"

	"github.com/bidirekt/broker/internal/components/access"
	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/components/respond"
	"github.com/bidirekt/broker/internal/model"
	"github.com/gofiber/fiber/v3"
	"github.com/guregu/null"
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

	activityType, ok := requestedType(ctx)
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

func requestedType(ctx fiber.Ctx) (activityType Type, ok bool) {
	query := ctx.Request().URI().QueryArgs()
	if !query.Has(typeParam) {
		return TypeAll, true
	}

	activityType = Type(query.Peek(typeParam))

	return activityType, slices.Contains(types, activityType)
}

func requestedEnvironmentID(ctx fiber.Ctx) (environmentID null.Int, ok bool) {
	query := ctx.Request().URI().QueryArgs()
	if !query.Has(environmentParam) {
		return null.Int{}, true
	}

	id, ok := pages.ParsePositiveInteger(string(query.Peek(environmentParam)))

	return null.IntFrom(id), ok
}

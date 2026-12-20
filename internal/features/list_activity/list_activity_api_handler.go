package list_activity

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ListActivityApiHandler struct {
	useCase *ListActivityUseCase
}

func NewListActivityApiHandler(useCase *ListActivityUseCase) *ListActivityApiHandler {
	return &ListActivityApiHandler{useCase: useCase}
}

func (this *ListActivityApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	activityType, ok := pages.RequestedTab(ctx, typeParam, types)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidTypeMessage)
	}

	environmentID, ok := pages.RequestedEnvironmentID(ctx, environmentParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidEnvironmentMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListActivityInput{
		Type:          activityType,
		EnvironmentID: environmentID,
		Name:          ctx.Query(nameParam),
		Page:          page,
	})
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListActivityResponseBody(activityType, page, pageCount, output))
}

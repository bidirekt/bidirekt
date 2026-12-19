package show_compatibility

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ShowCompatibilityApiHandler struct {
	useCase *ShowCompatibilityUseCase
}

func NewShowCompatibilityApiHandler(useCase *ShowCompatibilityUseCase) *ShowCompatibilityApiHandler {
	return &ShowCompatibilityApiHandler{useCase: useCase}
}

func (this *ShowCompatibilityApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidTabMessage)
	}

	environmentID, ok := pages.RequestedEnvironmentID(ctx, environmentParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidEnvironmentMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowCompatibilityInput{
		Tab:           tab,
		EnvironmentID: environmentID,
		Name:          ctx.Query(nameParam),
		Open:          ctx.Query(openParam),
		Page:          page,
	})
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowCompatibilityResponseBody(tab, page, pageCount, output))
}

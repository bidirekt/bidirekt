package list_environment_pages

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ListEnvironmentPagesApiHandler struct {
	useCase *ListEnvironmentPagesUseCase
}

func NewListEnvironmentPagesApiHandler(useCase *ListEnvironmentPagesUseCase) *ListEnvironmentPagesApiHandler {
	return &ListEnvironmentPagesApiHandler{useCase: useCase}
}

func (this *ListEnvironmentPagesApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListEnvironmentPagesInput{Page: page})

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListEnvironmentPagesResponseBody(page, pageCount, output))
}

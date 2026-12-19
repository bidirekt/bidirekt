package list_environment_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ListEnvironmentDeploymentsApiHandler struct {
	useCase *ListEnvironmentDeploymentsUseCase
}

func NewListEnvironmentDeploymentsApiHandler(useCase *ListEnvironmentDeploymentsUseCase) *ListEnvironmentDeploymentsApiHandler {
	return &ListEnvironmentDeploymentsApiHandler{useCase: useCase}
}

func (this *ListEnvironmentDeploymentsApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Query(environmentIDParam))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidIDMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	input := ListEnvironmentDeploymentsInput{
		EnvironmentID: environmentID,
		Name:          ctx.Query(nameParam),
		Page:          page,
	}
	output := this.useCase.Execute(ctx.Context(), input)
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListEnvironmentDeploymentsResponseBody(input, pageCount, output))
}

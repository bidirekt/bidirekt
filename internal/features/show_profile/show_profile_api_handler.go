package show_profile

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ShowProfileApiHandler struct {
	useCase *ShowProfileUseCase
}

func NewShowProfileApiHandler(useCase *ShowProfileUseCase) *ShowProfileApiHandler {
	return &ShowProfileApiHandler{useCase: useCase}
}

func (this *ShowProfileApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	principal, _ := access.PrincipalFrom(ctx)
	output := this.useCase.Execute(ctx.Context(), ShowProfileInput{UserID: principal.UserID, Page: page})

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowProfileResponseBody(principal, page, pageCount, output, time.Now()))
}

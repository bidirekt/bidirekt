package list_participant_pages

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ListParticipantPagesApiHandler struct {
	useCase *ListParticipantPagesUseCase
}

func NewListParticipantPagesApiHandler(useCase *ListParticipantPagesUseCase) *ListParticipantPagesApiHandler {
	return &ListParticipantPagesApiHandler{useCase: useCase}
}

func (this *ListParticipantPagesApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidTabMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListParticipantPagesInput{Tab: tab, Name: ctx.Query(nameParam), Page: page})

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListParticipantPagesResponseBody(tab, page, pageCount, output))
}

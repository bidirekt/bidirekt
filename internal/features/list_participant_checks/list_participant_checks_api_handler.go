package list_participant_checks

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ListParticipantChecksApiHandler struct {
	useCase *ListParticipantChecksUseCase
}

func NewListParticipantChecksApiHandler(useCase *ListParticipantChecksUseCase) *ListParticipantChecksApiHandler {
	return &ListParticipantChecksApiHandler{useCase: useCase}
}

func (this *ListParticipantChecksApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(nameParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidTabMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListParticipantChecksInput{Name: name, Tab: tab, Page: page})
	if output.Status == ParticipantNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListParticipantChecksResponseBody(tab, page, pageCount, output))
}

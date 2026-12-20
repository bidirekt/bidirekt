package show_participant_versions

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ShowParticipantVersionsApiHandler struct {
	useCase *ShowParticipantVersionsUseCase
}

func NewShowParticipantVersionsApiHandler(useCase *ShowParticipantVersionsUseCase) *ShowParticipantVersionsApiHandler {
	return &ShowParticipantVersionsApiHandler{useCase: useCase}
}

func (this *ShowParticipantVersionsApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowParticipantVersionsInput{Name: name, Page: page})
	if output.Status == ParticipantVersionsParticipantNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowParticipantVersionsResponseBody(page, pageCount, output))
}

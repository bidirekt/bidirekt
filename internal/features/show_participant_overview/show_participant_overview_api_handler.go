package show_participant_overview

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ShowParticipantOverviewApiHandler struct {
	useCase *ShowParticipantOverviewUseCase
}

func NewShowParticipantOverviewApiHandler(useCase *ShowParticipantOverviewUseCase) *ShowParticipantOverviewApiHandler {
	return &ShowParticipantOverviewApiHandler{useCase: useCase}
}

func (this *ShowParticipantOverviewApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	callsPage, ok := pages.RequestedPage(ctx, callsPageQuery)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidCallsPageMessage)
	}

	calledByPage, ok := pages.RequestedPage(ctx, calledByPageQuery)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidCalledByPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowParticipantOverviewInput{Name: name, CallsPage: callsPage, CalledByPage: calledByPage})
	if output.Status == ParticipantNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	}

	callsPageCount := pages.PageCount(output.CallsTotal)
	calledByPageCount := pages.PageCount(output.CalledByTotal)
	if callsPage > callsPageCount || calledByPage > calledByPageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	body := toShowParticipantOverviewResponseBody(output)
	body.CallsPage, body.CallsPageCount = callsPage, callsPageCount
	body.CalledByPage, body.CalledByPageCount = calledByPage, calledByPageCount

	return ctx.Status(fiber.StatusOK).JSON(body)
}

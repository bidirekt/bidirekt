package show_participant_overview

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_participant_overview.html
var pageFiles embed.FS

type ShowParticipantOverviewUiHandler struct {
	useCase *ShowParticipantOverviewUseCase
}

func NewShowParticipantOverviewUiHandler(useCase *ShowParticipantOverviewUseCase) *ShowParticipantOverviewUiHandler {
	return &ShowParticipantOverviewUiHandler{useCase: useCase}
}

func (this *ShowParticipantOverviewUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	name := ctx.Params(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.NotFound(ctx)
	}

	callsPage, ok := pages.RequestedPage(ctx, callsPageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	calledByPage, ok := pages.RequestedPage(ctx, calledByPageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowParticipantOverviewInput{Name: name, CallsPage: callsPage, CalledByPage: calledByPage})
	if output.Status == ParticipantNotFound {
		return respond.Missing(ctx, "No participant named "+name, pages.BackLink{URL: "/participants", Label: "Back to participants"})
	}

	callsPager, ok := pages.NewPager(ctx, callsPageParam, callsPage, output.CallsTotal)
	if !ok {
		return respond.NotFound(ctx)
	}

	calledByPager, ok := pages.NewPager(ctx, calledByPageParam, calledByPage, output.CalledByTotal)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showParticipantOverviewTemplate, newShowParticipantOverviewPage(output, callsPager, calledByPager))
}

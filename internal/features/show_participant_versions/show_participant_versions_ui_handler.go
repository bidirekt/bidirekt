package show_participant_versions

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_participant_versions.html
var pageFiles embed.FS

type ShowParticipantVersionsUiHandler struct {
	useCase *ShowParticipantVersionsUseCase
}

func NewShowParticipantVersionsUiHandler(useCase *ShowParticipantVersionsUseCase) *ShowParticipantVersionsUiHandler {
	return &ShowParticipantVersionsUiHandler{useCase: useCase}
}

func (this *ShowParticipantVersionsUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	name := ctx.Params(participantNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.NotFound(ctx)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowParticipantVersionsInput{Name: name, Page: page})
	if output.Status == ParticipantVersionsParticipantNotFound {
		return respond.Missing(ctx, "No participant named "+name, pages.BackLink{URL: "/participants", Label: "Back to participants"})
	}

	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showParticipantVersionsTemplate, newShowParticipantVersionsPage(output, pager))
}

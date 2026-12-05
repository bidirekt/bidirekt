package list_participant_deployments

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed list_participant_deployments.html
var pageFiles embed.FS

type ListParticipantDeploymentsUiHandler struct {
	useCase *ListParticipantDeploymentsUseCase
}

func NewListParticipantDeploymentsUiHandler(useCase *ListParticipantDeploymentsUseCase) *ListParticipantDeploymentsUiHandler {
	return &ListParticipantDeploymentsUiHandler{useCase: useCase}
}

func (this *ListParticipantDeploymentsUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	participantName := ctx.Params(participantNameParam)
	if validations.ParticipantName(participantName) != nil {
		return respond.NotFound(ctx)
	}

	environmentID, ok := pages.RequestedEnvironmentID(ctx, environmentParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ListParticipantDeploymentsInput{
		ParticipantName: participantName,
		EnvironmentID:   environmentID,
		Page:            page,
	})
	if output.Status == ParticipantNotFound {
		return respond.Missing(ctx, "No participant named "+participantName, pages.BackLink{URL: "/participants", Label: "Back to participants"})
	}
	if output.Status != DeploymentsListed {
		return respond.NotFound(ctx)
	}

	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, listParticipantDeploymentsTemplate, newListParticipantDeploymentsPage(output, pager))
}

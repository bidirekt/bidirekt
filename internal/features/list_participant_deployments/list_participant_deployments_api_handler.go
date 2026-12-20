package list_participant_deployments

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ListParticipantDeploymentsApiHandler struct {
	useCase *ListParticipantDeploymentsUseCase
}

func NewListParticipantDeploymentsApiHandler(useCase *ListParticipantDeploymentsUseCase) *ListParticipantDeploymentsApiHandler {
	return &ListParticipantDeploymentsApiHandler{useCase: useCase}
}

func (this *ListParticipantDeploymentsApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	participantName := ctx.Query(participantNameParam)
	if validations.ParticipantName(participantName) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	environmentID, ok := pages.RequestedEnvironmentID(ctx, environmentParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidEnvironmentMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListParticipantDeploymentsInput{
		ParticipantName: participantName,
		EnvironmentID:   environmentID,
		Page:            page,
	})
	switch output.Status {
	case ParticipantNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, ParticipantNotFoundMessage)
	case EnvironmentNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListParticipantDeploymentsResponseBody(page, pageCount, output))
}

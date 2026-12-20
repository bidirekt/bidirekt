package show_contract_version

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ShowContractVersionApiHandler struct {
	useCase *ShowContractVersionUseCase
}

func NewShowContractVersionApiHandler(useCase *ShowContractVersionUseCase) *ShowContractVersionApiHandler {
	return &ShowContractVersionApiHandler{useCase: useCase}
}

func (this *ShowContractVersionApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	participantName := ctx.Query(participantNameParam)
	if validations.ParticipantName(participantName) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	version := ctx.Query(versionParam)
	if version == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidVersionMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowContractVersionInput{ParticipantName: participantName, Version: version})
	if output.Status == ContractVersionNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, ContractVersionNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowContractVersionResponseBody(output))
}

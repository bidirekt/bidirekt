package show_contract_version

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_contract_version.html
var pageFiles embed.FS

type ShowContractVersionUiHandler struct {
	useCase *ShowContractVersionUseCase
}

func NewShowContractVersionUiHandler(useCase *ShowContractVersionUseCase) *ShowContractVersionUiHandler {
	return &ShowContractVersionUiHandler{useCase: useCase}
}

func (this *ShowContractVersionUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	participantName := ctx.Params(participantNameParam)
	if validations.ParticipantName(participantName) != nil {
		return respond.NotFound(ctx)
	}

	version, ok := pages.ParsePathSegment(ctx.Params(versionParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowContractVersionInput{ParticipantName: participantName, Version: version})
	if output.Status == ContractVersionNotFound {
		return respond.Missing(ctx, "No version "+version+" of "+participantName, pages.BackLink{URL: "/participants", Label: "Back to participants"})
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showContractVersionTemplate, newShowContractVersionPage(output))
}

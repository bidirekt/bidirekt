package show_graph

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_graph.html
var pageFiles embed.FS

type ShowGraphUiHandler struct {
	useCase *ShowGraphUseCase
}

func NewShowGraphUiHandler(useCase *ShowGraphUseCase) *ShowGraphUiHandler {
	return &ShowGraphUiHandler{useCase: useCase}
}

func (this *ShowGraphUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	name := ctx.Params(graphNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowGraphInput{Name: name})
	if output.Status == GraphNotFound {
		return respond.Missing(ctx, "No GraphQL graph named "+name, pages.BackLink{URL: "/participants", Label: "Back to participants"})
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showGraphTemplate, newShowGraphPage(output))
}

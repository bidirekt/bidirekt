package show_publication

import (
	"embed"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_publication.html
var pageFiles embed.FS

type ShowPublicationUiHandler struct {
	useCase *ShowPublicationUseCase
}

func NewShowPublicationUiHandler(useCase *ShowPublicationUseCase) *ShowPublicationUiHandler {
	return &ShowPublicationUiHandler{useCase: useCase}
}

func (this *ShowPublicationUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	publicationID, ok := pages.ParsePositiveInteger(ctx.Params(publicationIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowPublicationInput{PublicationID: publicationID})
	if output.Status == PublicationNotFound {
		return respond.Missing(ctx, "No publication with ID "+strconv.FormatInt(publicationID, 10), pages.BackLink{URL: "/activity", Label: "See all activity"})
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showPublicationTemplate, toShowPublicationPage(output.Publication))
}

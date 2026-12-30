package show_publication

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ShowPublicationApiHandler struct {
	useCase *ShowPublicationUseCase
}

func NewShowPublicationApiHandler(useCase *ShowPublicationUseCase) *ShowPublicationApiHandler {
	return &ShowPublicationApiHandler{useCase: useCase}
}

func (this *ShowPublicationApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	publicationID, ok := pages.ParsePositiveInteger(ctx.Query(publicationIDParam))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidIDMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowPublicationInput{PublicationID: publicationID})
	if output.Status == PublicationNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, PublicationNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowPublicationResponseBody(output.Publication))
}

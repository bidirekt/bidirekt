package show_graph

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ShowGraphApiHandler struct {
	useCase *ShowGraphUseCase
}

func NewShowGraphApiHandler(useCase *ShowGraphUseCase) *ShowGraphApiHandler {
	return &ShowGraphApiHandler{useCase: useCase}
}

func (this *ShowGraphApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	name := ctx.Query(graphNameParam)
	if validations.ParticipantName(name) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidNameMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowGraphInput{Name: name})
	if output.Status == GraphNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, GraphNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowGraphResponseBody(output))
}

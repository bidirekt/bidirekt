package show_check

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type ShowCheckApiHandler struct {
	useCase *ShowCheckUseCase
}

func NewShowCheckApiHandler(useCase *ShowCheckUseCase) *ShowCheckApiHandler {
	return &ShowCheckApiHandler{useCase: useCase}
}

func (this *ShowCheckApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	checkID, ok := pages.ParsePositiveInteger(ctx.Query(checkIDParam))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidIDMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowCheckInput{CheckID: checkID})
	if output.Status == CheckNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, CheckNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowCheckResponseBody(output))
}

package show_overview

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

const apiDays = 30

type ShowOverviewApiHandler struct {
	useCase *ShowOverviewUseCase
}

func NewShowOverviewApiHandler(useCase *ShowOverviewUseCase) *ShowOverviewApiHandler {
	return &ShowOverviewApiHandler{useCase: useCase}
}

func (this *ShowOverviewApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ShowOverviewInput{Now: time.Now(), Days: apiDays})

	return ctx.Status(fiber.StatusOK).JSON(toShowOverviewResponseBody(output))
}

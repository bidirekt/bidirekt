package rename_environment

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type RenameEnvironmentApiHandler struct {
	useCase *RenameEnvironmentUseCase
}

func NewRenameEnvironmentApiHandler(useCase *RenameEnvironmentUseCase) *RenameEnvironmentApiHandler {
	return &RenameEnvironmentApiHandler{useCase: useCase}
}

func (this *RenameEnvironmentApiHandler) ShowRename(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	environmentID, ok := pages.ParsePositiveInteger(ctx.Query(environmentIDParam))
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidIDMessage)
	}

	output := this.useCase.FindEnvironment(ctx.Context(), environmentID)
	if output.Status == EnvironmentNotFound {
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toShowEnvironmentRenameResponseBody(output))
}

func (this *RenameEnvironmentApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsSignedInAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &RenameEnvironmentRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || validations.UnpaddedValue(requestBody.OldName) != nil || validations.UnpaddedValue(requestBody.NewName) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, EnvironmentInvalidInputMessage)
	}

	output := this.useCase.RenameByName(ctx.Context(), RenameEnvironmentByNameInput{OldName: requestBody.OldName, NewName: requestBody.NewName})
	switch output.Status {
	case EnvironmentRenamed:
		return ctx.Status(fiber.StatusOK).JSON(RenameEnvironmentResponseBody{Message: EnvironmentRenamedMessage})
	case EnvironmentNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, EnvironmentNotFoundMessage)
	case EnvironmentInUse:
		return ctx.Status(fiber.StatusConflict).JSON(toEnvironmentInUseResponseBody(output))
	}

	return respond.Problem(ctx, newNameRefusedStatus(output.Status), newNameRefusedMessage(output.Status))
}

func newNameRefusedStatus(status RenameEnvironmentStatus) int {
	if status == NewNameTaken {
		return fiber.StatusConflict
	}

	return fiber.StatusBadRequest
}

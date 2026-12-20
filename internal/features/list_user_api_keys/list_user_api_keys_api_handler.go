package list_user_api_keys

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ListUserAPIKeysApiHandler struct {
	useCase *ListUserAPIKeysUseCase
}

func NewListUserAPIKeysApiHandler(useCase *ListUserAPIKeysUseCase) *ListUserAPIKeysApiHandler {
	return &ListUserAPIKeysApiHandler{useCase: useCase}
}

func (this *ListUserAPIKeysApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	userUUID := ctx.Query(userUUIDParam)
	if validations.UUID(userUUID) != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidUUIDMessage)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.Problem(ctx, fiber.StatusBadRequest, InvalidPageMessage)
	}

	output := this.useCase.Execute(ctx.Context(), ListUserAPIKeysInput{UserUUID: userUUID, Page: page})
	switch output.Status {
	case UserNotFound:
		return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
	case TargetIsTheAdmin:
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	pageCount := pages.PageCount(output.Total)
	if page > pageCount {
		return respond.Problem(ctx, fiber.StatusNotFound, PageNotFoundMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(toListUserAPIKeysResponseBody(page, pageCount, output, time.Now()))
}

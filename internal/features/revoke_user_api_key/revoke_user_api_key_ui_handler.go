package revoke_user_api_key

import (
	"embed"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed revoke_user_api_key.html
var pageFiles embed.FS

type RevokeUserAPIKeyUiHandler struct {
	useCase       *RevokeUserAPIKeyUseCase
	sessionKeeper *sessions.Keeper
}

func NewRevokeUserAPIKeyUiHandler(useCase *RevokeUserAPIKeyUseCase, sessionKeeper *sessions.Keeper) *RevokeUserAPIKeyUiHandler {
	return &RevokeUserAPIKeyUiHandler{useCase: useCase, sessionKeeper: sessionKeeper}
}

func (this *RevokeUserAPIKeyUiHandler) ShowConfirmation(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return this.respondForbidden(ctx)
	}

	userID, ok := pages.ParsePositiveInteger(ctx.Params(userIDParam))
	if !ok {
		return this.respondUserNotFound(ctx)
	}

	apiKeyID, ok := pages.ParsePositiveInteger(ctx.Params(apiKeyIDParam))
	if !ok {
		return this.respondAPIKeyNotFound(ctx)
	}

	output := this.useCase.FindAPIKey(ctx.Context(), RevokeUserAPIKeyInput{UserID: userID, APIKeyID: apiKeyID})
	if output.Status != APIKeyFound {
		return this.respondRefusal(ctx, output.Status)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, revokeUserAPIKeyTemplate, RevokeUserAPIKeyPage{
		UserID:      userID,
		APIKeyID:    apiKeyID,
		Name:        output.Name,
		Email:       output.Email,
		APIKeysPath: userAPIKeysPath(userID),
	})
}

func (this *RevokeUserAPIKeyUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return this.respondForbidden(ctx)
	}

	userID, ok := pages.ParsePositiveInteger(ctx.Params(userIDParam))
	if !ok {
		return this.respondUserNotFound(ctx)
	}

	apiKeyID, ok := pages.ParsePositiveInteger(ctx.Params(apiKeyIDParam))
	if !ok {
		return this.respondAPIKeyNotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), RevokeUserAPIKeyInput{UserID: userID, APIKeyID: apiKeyID})
	if output.Status != APIKeyRevoked {
		return this.respondRefusal(ctx, output.Status)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, fmt.Sprintf(APIKeyRevokedMessageFormat, output.Name))
	return pages.Redirect(ctx, userAPIKeysPath(userID))
}

func (this *RevokeUserAPIKeyUiHandler) respondRefusal(ctx fiber.Ctx, status RevokeUserAPIKeyStatus) error {
	switch status {
	case UserNotFound:
		return this.respondUserNotFound(ctx)
	case TargetIsTheAdmin:
		return this.respondForbidden(ctx)
	}

	return this.respondAPIKeyNotFound(ctx)
}

func (this *RevokeUserAPIKeyUiHandler) respondForbidden(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
}

func (this *RevokeUserAPIKeyUiHandler) respondUserNotFound(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusNotFound, UserNotFoundMessage)
}

func (this *RevokeUserAPIKeyUiHandler) respondAPIKeyNotFound(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusNotFound, APIKeyNotFoundMessage)
}

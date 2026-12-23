package refresh_token

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/gofiber/fiber/v3"
)

type RefreshTokenApiHandler struct {
	useCase  *RefreshTokenUseCase
	settings config.Settings
}

func NewRefreshTokenApiHandler(useCase *RefreshTokenUseCase, settings config.Settings) *RefreshTokenApiHandler {
	return &RefreshTokenApiHandler{useCase: useCase, settings: settings}
}

func (this *RefreshTokenApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &RefreshTokenRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.RefreshToken == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, RefreshTokenInvalidInputMessage)
	}

	output := this.useCase.Execute(ctx.Context(), RefreshTokenInput{RefreshToken: requestBody.RefreshToken})
	if output.Status == RefreshTokenInvalid {
		return RespondRefreshTokenInvalid(ctx)
	}

	token, expiresAt, err := bearer.Issue(this.settings, tenant.From(ctx.Context()), output.UserID, output.SessionIDHash, time.Now())
	if err != nil {
		return err
	}

	return ctx.Status(fiber.StatusOK).JSON(TokenRefreshedResponseBody{
		Message:   TokenRefreshedMessage,
		Token:     token,
		ExpiresAt: expiresAt.UTC().Format(time.RFC3339),
	})
}

func RespondRefreshTokenInvalid(ctx fiber.Ctx) error {
	return respond.Problem(ctx, fiber.StatusUnauthorized, RefreshTokenInvalidMessage)
}

package sign_in

import (
	"encoding/json"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/gofiber/fiber/v3"
)

type SignInApiHandler struct {
	useCase      *SignInUseCase
	settings     config.Settings
	bearerKeeper *bearer.Keeper
}

func NewSignInApiHandler(useCase *SignInUseCase, settings config.Settings, bearerKeeper *bearer.Keeper) *SignInApiHandler {
	return &SignInApiHandler{useCase: useCase, settings: settings, bearerKeeper: bearerKeeper}
}

func (this *SignInApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SignInRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil {
		return this.respondInvalidInput(ctx)
	}

	if requestBody.Email == "" || requestBody.Password == "" {
		return this.respondInvalidInput(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), SignInInput{
		Email:    requestBody.Email,
		Password: requestBody.Password,
	})

	if output.Status == InvalidCredentials {
		return RespondInvalidCredentials(ctx)
	}

	refreshToken, sessionIDHash, started, err := this.bearerKeeper.StartRefreshSession(ctx.Context(), output.UserID, output.VerifiedPasswordHash)
	if err != nil {
		return err
	}

	if !started {
		return RespondInvalidCredentials(ctx)
	}

	token, expiresAt, err := bearer.Issue(this.settings, tenant.From(ctx.Context()), output.UserID, sessionIDHash, time.Now())
	if err != nil {
		return err
	}

	return ctx.Status(fiber.StatusOK).JSON(SignedInResponseBody{
		Message:      SignedInMessage,
		Token:        token,
		ExpiresAt:    expiresAt.UTC().Format(time.RFC3339),
		RefreshToken: refreshToken,
	})
}

func (this *SignInApiHandler) Email(ctx fiber.Ctx) string {
	requestBody := SignInRequestBody{}
	if err := json.Unmarshal(ctx.Body(), &requestBody); err != nil {
		return ""
	}

	return requestBody.Email
}

func (this *SignInApiHandler) respondInvalidInput(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(SignInResponseBody{
		Message: SignInInvalidInputMessage,
	})
}

func RespondInvalidCredentials(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusUnauthorized).JSON(SignInResponseBody{
		Message: ApiInvalidCredentialsMessage,
	})
}

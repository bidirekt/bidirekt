package update_profile

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type UpdateProfileUiHandler struct {
	useCase       *UpdateProfileUseCase
	sessionKeeper *sessions.Keeper
	renderProfile func(ctx fiber.Ctx, status int, field, message string) error
}

func NewUpdateProfileUiHandler(
	useCase *UpdateProfileUseCase,
	sessionKeeper *sessions.Keeper,
	renderProfile func(ctx fiber.Ctx, status int, field, message string) error,
) *UpdateProfileUiHandler {
	return &UpdateProfileUiHandler{useCase: useCase, sessionKeeper: sessionKeeper, renderProfile: renderProfile}
}

func (this *UpdateProfileUiHandler) UpdateProfile(ctx fiber.Ctx) error {
	principal, _ := access.PrincipalFrom(ctx)
	session, _ := access.SessionFrom(ctx)
	output, err := this.useCase.Execute(ctx.Context(), UpdateProfileInput{
		UserID:            principal.UserID,
		KeptSessionIDHash: session.IDHash,
		CurrentPassword:   ctx.FormValue(currentPasswordFormField),
		NewPassword:       ctx.FormValue(newPasswordFormField),
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case CurrentPasswordWrong:
		return this.renderProfile(ctx, fiber.StatusBadRequest, currentPasswordFormField, CurrentPasswordWrongMessage)
	case PasswordInvalid:
		return this.renderProfile(ctx, fiber.StatusBadRequest, newPasswordFormField, PasswordInvalidMessage)
	}

	this.sessionKeeper.AddMessage(ctx, model.MessageSuccess, PasswordChangedMessage)
	return pages.Redirect(ctx, profilePath)
}

func (this *UpdateProfileUiHandler) RespondTooManyAttempts(ctx fiber.Ctx) error {
	return this.renderProfile(ctx, fiber.StatusTooManyRequests, "", TooManyProfileAttemptsMessage)
}

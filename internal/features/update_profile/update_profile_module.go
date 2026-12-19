package update_profile

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

func Register(kernel *components.Components, renderProfile func(ctx fiber.Ctx, status int, field, message string) error) {
	useCase := NewUpdateProfileUseCase(repository.NewUserRepository(kernel.Databases))
	uiHandler := NewUpdateProfileUiHandler(useCase, kernel.SessionKeeper, renderProfile)
	kernel.Server.Post(profilePath, newUpdateProfileLimiter(uiHandler.RespondTooManyAttempts), uiHandler.UpdateProfile)
}

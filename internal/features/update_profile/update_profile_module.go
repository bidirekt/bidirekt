package update_profile

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

func RegisterAPI(kernel *components.Components, limiter fiber.Handler) {
	apiHandler := NewUpdateProfileApiHandler(NewUpdateProfileUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/update-profile", limiter, apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, limiter fiber.Handler, renderProfile func(ctx fiber.Ctx, status int, field, message string) error) {
	uiHandler := NewUpdateProfileUiHandler(NewUpdateProfileUseCase(repository.NewUserRepository(kernel.Databases)), kernel.SessionKeeper, renderProfile)
	kernel.Server.Post(profilePath, limiter, uiHandler.UpdateProfile)
}

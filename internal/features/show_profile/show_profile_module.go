package show_profile

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewShowProfileApiHandler(NewShowProfileUseCase(repository.NewAPIKeyRepository(kernel.Databases)))
	kernel.Server.Get("/api/show-profile", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) (renderFirstPage func(ctx fiber.Ctx, status int, field, message string) error) {
	uiHandler := NewShowProfileUiHandler(NewShowProfileUseCase(repository.NewAPIKeyRepository(kernel.Databases)))
	kernel.Server.Get(profilePath, uiHandler.Handle)

	return uiHandler.RenderFirstPage
}

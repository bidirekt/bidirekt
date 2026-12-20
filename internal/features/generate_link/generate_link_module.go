package generate_link

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewGenerateLinkApiHandler(newGenerateLinkUseCase(kernel))
	kernel.Server.Post("/api/generate-link", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewGenerateLinkUiHandler(newGenerateLinkUseCase(kernel))
	kernel.Server.Post("/users/:id/link", uiHandler.Handle)
}

func newGenerateLinkUseCase(kernel *components.Components) *GenerateLinkUseCase {
	return NewGenerateLinkUseCase(
		repository.NewUserRepository(kernel.Databases),
		repository.NewOneTimeLinkRepository(kernel.Databases),
		kernel.Settings.PublicURL,
	)
}

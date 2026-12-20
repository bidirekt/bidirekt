package generate_link

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	linkRepository := repository.NewOneTimeLinkRepository(kernel.Databases)
	useCase := NewGenerateLinkUseCase(userRepository, linkRepository, kernel.Settings.PublicURL)
	uiHandler := NewGenerateLinkUiHandler(useCase)
	kernel.Server.Post("/users/:id/link", uiHandler.Handle)
}

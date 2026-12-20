package create_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewCreateAPIKeyApiHandler(NewCreateAPIKeyUseCase(repository.NewAPIKeyRepository(kernel.Databases)))
	kernel.Server.Post("/api/create-api-key", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewCreateAPIKeyUiHandler(NewCreateAPIKeyUseCase(repository.NewAPIKeyRepository(kernel.Databases)))
	kernel.Server.Get(newAPIKeyPath, uiHandler.ShowForm)
	kernel.Server.Post(newAPIKeyPath, uiHandler.CreateAPIKey)
}

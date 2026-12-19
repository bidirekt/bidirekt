package create_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	apiKeyRepository := repository.NewAPIKeyRepository(kernel.Databases)
	useCase := NewCreateAPIKeyUseCase(apiKeyRepository)
	uiHandler := NewCreateAPIKeyUiHandler(useCase)
	kernel.Server.Get(newAPIKeyPath, uiHandler.ShowForm)
	kernel.Server.Post(newAPIKeyPath, uiHandler.CreateAPIKey)
}

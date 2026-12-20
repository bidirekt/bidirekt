package revoke_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	apiKeyRepository := repository.NewAPIKeyRepository(kernel.Databases)
	useCase := NewRevokeAPIKeyUseCase(apiKeyRepository)
	uiHandler := NewRevokeAPIKeyUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/profile/api-keys/:id/revoke", uiHandler.ShowConfirmation)
	kernel.Server.Post("/profile/api-keys/:id/revoke", uiHandler.Handle)
}

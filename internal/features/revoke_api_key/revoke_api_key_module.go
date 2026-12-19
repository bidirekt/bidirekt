package revoke_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewRevokeAPIKeyApiHandler(NewRevokeAPIKeyUseCase(repository.NewAPIKeyRepository(kernel.Databases)))
	kernel.Server.Post("/api/revoke-api-key", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewRevokeAPIKeyUiHandler(NewRevokeAPIKeyUseCase(repository.NewAPIKeyRepository(kernel.Databases)), kernel.SessionKeeper)
	kernel.Server.Get("/profile/api-keys/:id/revoke", uiHandler.ShowConfirmation)
	kernel.Server.Post("/profile/api-keys/:id/revoke", uiHandler.Handle)
}

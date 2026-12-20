package revoke_user_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewRevokeUserAPIKeyApiHandler(newRevokeUserAPIKeyUseCase(kernel))
	kernel.Server.Post("/api/revoke-user-api-key", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewRevokeUserAPIKeyUiHandler(newRevokeUserAPIKeyUseCase(kernel), kernel.SessionKeeper)
	kernel.Server.Get("/users/:id/api-keys/:keyId/revoke", uiHandler.ShowConfirmation)
	kernel.Server.Post("/users/:id/api-keys/:keyId/revoke", uiHandler.Handle)
}

func newRevokeUserAPIKeyUseCase(kernel *components.Components) *RevokeUserAPIKeyUseCase {
	return NewRevokeUserAPIKeyUseCase(repository.NewUserRepository(kernel.Databases), repository.NewAPIKeyRepository(kernel.Databases))
}

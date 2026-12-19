package revoke_user_api_key

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	apiKeyRepository := repository.NewAPIKeyRepository(kernel.Databases)
	useCase := NewRevokeUserAPIKeyUseCase(userRepository, apiKeyRepository)
	uiHandler := NewRevokeUserAPIKeyUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/users/:id/api-keys/:keyId/revoke", uiHandler.ShowConfirmation)
	kernel.Server.Post("/users/:id/api-keys/:keyId/revoke", uiHandler.Handle)
}

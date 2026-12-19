package list_user_api_keys

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListUserAPIKeysApiHandler(newListUserAPIKeysUseCase(kernel))
	kernel.Server.Get("/api/list-user-api-keys", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListUserAPIKeysUiHandler(newListUserAPIKeysUseCase(kernel))
	kernel.Server.Get("/users/:id/api-keys", uiHandler.Handle)
}

func newListUserAPIKeysUseCase(kernel *components.Components) *ListUserAPIKeysUseCase {
	return NewListUserAPIKeysUseCase(repository.NewUserRepository(kernel.Databases), repository.NewAPIKeyRepository(kernel.Databases))
}

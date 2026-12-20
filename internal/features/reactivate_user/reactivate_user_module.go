package reactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewReactivateUserApiHandler(NewReactivateUserUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/reactivate-user", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewReactivateUserUiHandler(NewReactivateUserUseCase(repository.NewUserRepository(kernel.Databases)), kernel.SessionKeeper)
	kernel.Server.Post("/users/:id/reactivate", uiHandler.Handle)
}

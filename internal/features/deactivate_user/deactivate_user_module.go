package deactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewDeactivateUserApiHandler(NewDeactivateUserUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/deactivate-user", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewDeactivateUserUiHandler(NewDeactivateUserUseCase(repository.NewUserRepository(kernel.Databases)), kernel.SessionKeeper)
	kernel.Server.Get("/users/:id/deactivate", uiHandler.ShowConfirmation)
	kernel.Server.Post("/users/:id/deactivate", uiHandler.Handle)
}

package deactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	useCase := NewDeactivateUserUseCase(userRepository)
	uiHandler := NewDeactivateUserUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/users/:id/deactivate", uiHandler.ShowConfirmation)
	kernel.Server.Post("/users/:id/deactivate", uiHandler.Handle)
}

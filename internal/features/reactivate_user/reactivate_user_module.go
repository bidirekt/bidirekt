package reactivate_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	useCase := NewReactivateUserUseCase(userRepository)
	uiHandler := NewReactivateUserUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Post("/users/:id/reactivate", uiHandler.Handle)
}

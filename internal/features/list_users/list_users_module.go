package list_users

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	useCase := NewListUsersUseCase(userRepository)
	uiHandler := NewListUsersUiHandler(useCase)
	kernel.Server.Get("/users", uiHandler.Handle)
}

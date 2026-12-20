package list_users

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewListUsersApiHandler(NewListUsersUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Get("/api/list-users", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewListUsersUiHandler(NewListUsersUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Get("/users", uiHandler.Handle)
}

package edit_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewEditUserApiHandler(NewEditUserUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/edit-user", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewEditUserUiHandler(NewEditUserUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Get("/users/:id/edit", uiHandler.ShowForm)
	kernel.Server.Post("/users/:id/edit", uiHandler.EditUser)
}

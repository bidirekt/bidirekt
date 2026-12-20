package setup_admin

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewSetupAdminApiHandler(NewSetupAdminUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/setup", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewSetupAdminUiHandler(NewSetupAdminUseCase(repository.NewUserRepository(kernel.Databases)), kernel.SessionKeeper)
	kernel.Server.Get("/setup", uiHandler.ShowForm)
	kernel.Server.Post("/setup", uiHandler.SetUp)
}

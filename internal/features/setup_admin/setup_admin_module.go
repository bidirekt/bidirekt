package setup_admin

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	useCase := NewSetupAdminUseCase(userRepository)
	uiHandler := NewSetupAdminUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/setup", uiHandler.ShowForm)
	kernel.Server.Post("/setup", uiHandler.SetUp)
}

package move_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewMoveEnvironmentApiHandler(NewMoveEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases)))
	kernel.Server.Post("/api/move-environment", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewMoveEnvironmentUiHandler(NewMoveEnvironmentUseCase(repository.NewEnvironmentRepository(kernel.Databases)))
	kernel.Server.Post("/environments/:id/move-up", uiHandler.MoveUp)
	kernel.Server.Post("/environments/:id/move-down", uiHandler.MoveDown)
}

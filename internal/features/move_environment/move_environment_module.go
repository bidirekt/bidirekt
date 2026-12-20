package move_environment

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	environmentRepository := repository.NewEnvironmentRepository(kernel.Databases)
	useCase := NewMoveEnvironmentUseCase(environmentRepository)
	uiHandler := NewMoveEnvironmentUiHandler(useCase)
	kernel.Server.Post("/environments/:id/move-up", uiHandler.MoveUp)
	kernel.Server.Post("/environments/:id/move-down", uiHandler.MoveDown)
}

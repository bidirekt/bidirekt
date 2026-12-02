package move_environment

import (
	"github.com/bidirekt/broker/internal/components"
	"github.com/bidirekt/broker/internal/repository"
)

func Register(kernel *components.Components) {
	environmentRepository := repository.NewEnvironmentRepository(kernel.Pool)
	useCase := NewMoveEnvironmentUseCase(environmentRepository)
	uiHandler := NewMoveEnvironmentUiHandler(useCase)
	kernel.Server.Post("/environments/:id/move-up", uiHandler.MoveUp)
	kernel.Server.Post("/environments/:id/move-down", uiHandler.MoveDown)
}

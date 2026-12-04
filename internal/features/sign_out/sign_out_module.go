package sign_out

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	sessionRepository := repository.NewSessionRepository(kernel.Pool)
	useCase := NewSignOutUseCase(sessionRepository)
	uiHandler := NewSignOutUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Post(signOutPath, uiHandler.SignOut)
}

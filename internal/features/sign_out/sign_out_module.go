package sign_out

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewSignOutApiHandler(NewSignOutUseCase(repository.NewSessionRepository(kernel.Databases)))
	kernel.Server.Post(apiSignOutPath, apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewSignOutUiHandler(NewSignOutUseCase(repository.NewSessionRepository(kernel.Databases)), kernel.SessionKeeper)
	kernel.Server.Post(signOutPath, uiHandler.SignOut)
}

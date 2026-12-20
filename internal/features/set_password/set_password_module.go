package set_password

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewSetPasswordApiHandler(newSetPasswordUseCase(kernel))
	kernel.Server.Post("/api/set-password", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewSetPasswordUiHandler(newSetPasswordUseCase(kernel), kernel.SessionKeeper)
	kernel.Server.Get("/set-password", uiHandler.ShowForm)
	kernel.Server.Post("/set-password", uiHandler.SetPassword)
}

func newSetPasswordUseCase(kernel *components.Components) *SetPasswordUseCase {
	return NewSetPasswordUseCase(repository.NewUserRepository(kernel.Databases), repository.NewOneTimeLinkRepository(kernel.Databases))
}

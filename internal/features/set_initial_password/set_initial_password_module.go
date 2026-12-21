package set_initial_password

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewSetInitialPasswordApiHandler(NewSetInitialPasswordUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/set-initial-password", kernel.AccountsDoor.Require(accounts.PurposeInitialPassword), apiHandler.Handle)
}

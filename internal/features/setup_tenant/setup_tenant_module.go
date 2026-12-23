package setup_tenant

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewSetupTenantApiHandler(NewSetupTenantUseCase(repository.NewUserRepository(kernel.Databases)))
	kernel.Server.Post("/api/setup-tenant", kernel.AccountsDoor.Require(accounts.PurposeSetupTenant), apiHandler.Handle)
}

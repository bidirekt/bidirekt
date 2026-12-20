package request_password_reset

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	useCase := NewRequestPasswordResetUseCase(
		repository.NewUserRepository(kernel.Databases),
		repository.NewOneTimeLinkRepository(kernel.Databases),
		kernel.Settings.PublicURL,
	)
	kernel.Server.Post("/api/request-password-reset", NewRequestPasswordResetApiHandler(useCase).Handle)
}

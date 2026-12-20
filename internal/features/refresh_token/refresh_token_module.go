package refresh_token

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	useCase := NewRefreshTokenUseCase(repository.NewSessionRepository(kernel.Databases), repository.NewUserRepository(kernel.Databases))
	apiHandler := NewRefreshTokenApiHandler(useCase, kernel.Settings)
	kernel.Server.Post(refreshTokenPath, apiHandler.Handle)
}

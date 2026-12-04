package update_profile

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Pool)
	apiKeyRepository := repository.NewAPIKeyRepository(kernel.Pool)
	useCase := NewUpdateProfileUseCase(userRepository, apiKeyRepository)
	uiHandler := NewUpdateProfileUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get(profilePath, uiHandler.ShowForm)
	kernel.Server.Post(profilePath, newUpdateProfileLimiter(uiHandler.RespondTooManyAttempts), uiHandler.UpdateProfile)
}

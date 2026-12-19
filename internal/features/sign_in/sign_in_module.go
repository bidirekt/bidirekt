package sign_in

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, limiter *SignInLimiter) {
	useCase := NewSignInUseCase(repository.NewUserRepository(kernel.Databases))
	apiHandler := NewSignInApiHandler(useCase, kernel.Settings)
	kernel.Server.Post("/api/sign-in", apiHandler.RequireJsonFromPublicOrigin, limiter.PerIP, limiter.PerAccount(apiHandler.Email), apiHandler.Handle)
}

func RegisterPages(kernel *components.Components, limiter *SignInLimiter) {
	useCase := NewSignInUseCase(repository.NewUserRepository(kernel.Databases))
	uiHandler := NewSignInUiHandler(useCase, kernel.SessionKeeper)
	kernel.Server.Get("/sign-in", uiHandler.ShowForm)
	kernel.Server.Post("/sign-in", uiHandler.RequireSameOrigin, limiter.PerIP, limiter.PerAccount(uiHandler.Email), uiHandler.SignIn)
}

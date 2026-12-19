package invite_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Register(kernel *components.Components) {
	userRepository := repository.NewUserRepository(kernel.Databases)
	useCase := NewInviteUserUseCase(userRepository, kernel.Settings.PublicURL)
	uiHandler := NewInviteUserUiHandler(useCase)
	kernel.Server.Get("/users/invite", uiHandler.ShowForm)
	kernel.Server.Post("/users/invite", uiHandler.Invite)
}

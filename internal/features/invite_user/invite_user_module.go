package invite_user

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components, createLinkAnswer bool) {
	apiHandler := NewInviteUserApiHandler(newInviteUserUseCase(kernel), createLinkAnswer)
	kernel.Server.Post("/api/invite-user", apiHandler.Handle)
}

func RegisterPages(kernel *components.Components) {
	uiHandler := NewInviteUserUiHandler(newInviteUserUseCase(kernel))
	kernel.Server.Get("/users/invite", uiHandler.ShowForm)
	kernel.Server.Post("/users/invite", uiHandler.Invite)
}

func newInviteUserUseCase(kernel *components.Components) *InviteUserUseCase {
	return NewInviteUserUseCase(repository.NewUserRepository(kernel.Databases), kernel.Settings.PublicURL)
}

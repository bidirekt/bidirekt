package deactivate_user

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type DeactivateUserStatus int

const (
	UserDeactivated DeactivateUserStatus = iota
	UserNotFound
	UserAlreadyDeactivated
	TargetIsTheAdmin
	UserFound
)

type DeactivateUserInput struct {
	UserID int64
}

type DeactivateUserOutput struct {
	Status DeactivateUserStatus
	User   *model.User
}

type DeactivateUserUseCase struct {
	userRepository *repository.UserRepository
}

func NewDeactivateUserUseCase(userRepository *repository.UserRepository) *DeactivateUserUseCase {
	return &DeactivateUserUseCase{userRepository: userRepository}
}

func (this *DeactivateUserUseCase) FindUser(ctx context.Context, input DeactivateUserInput) DeactivateUserOutput {
	user, found := this.userRepository.FindByID(ctx, input.UserID)
	if !found {
		return DeactivateUserOutput{Status: UserNotFound}
	}

	if user.Permission == model.PermissionAdmin {
		return DeactivateUserOutput{Status: TargetIsTheAdmin}
	}

	if user.State() == model.UserDeactivated {
		return DeactivateUserOutput{Status: UserAlreadyDeactivated, User: user}
	}

	return DeactivateUserOutput{Status: UserFound, User: user}
}

func (this *DeactivateUserUseCase) Execute(ctx context.Context, input DeactivateUserInput) DeactivateUserOutput {
	user, found := this.userRepository.FindByID(ctx, input.UserID)
	if !found {
		return DeactivateUserOutput{Status: UserNotFound}
	}

	if user.Permission == model.PermissionAdmin {
		return DeactivateUserOutput{Status: TargetIsTheAdmin}
	}

	if !this.userRepository.Deactivate(ctx, input.UserID) {
		return DeactivateUserOutput{Status: UserAlreadyDeactivated, User: user}
	}

	return DeactivateUserOutput{Status: UserDeactivated, User: user}
}

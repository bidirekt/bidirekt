package reactivate_user

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ReactivateUserStatus int

const (
	UserReactivated ReactivateUserStatus = iota
	UserNotFound
	UserAlreadyActive
	TargetIsTheAdmin
)

type ReactivateUserInput struct {
	UserID   int64
	UserUUID string
}

type ReactivateUserOutput struct {
	Status ReactivateUserStatus
	User   *model.User
}

type ReactivateUserUseCase struct {
	userRepository *repository.UserRepository
}

func NewReactivateUserUseCase(userRepository *repository.UserRepository) *ReactivateUserUseCase {
	return &ReactivateUserUseCase{userRepository: userRepository}
}

func (this *ReactivateUserUseCase) Execute(ctx context.Context, input ReactivateUserInput) ReactivateUserOutput {
	user, found := this.findUser(ctx, input)
	if !found {
		return ReactivateUserOutput{Status: UserNotFound}
	}

	if user.Permission == model.PermissionAdmin {
		return ReactivateUserOutput{Status: TargetIsTheAdmin}
	}

	if !this.userRepository.Reactivate(ctx, user.ID) {
		return ReactivateUserOutput{Status: UserAlreadyActive, User: user}
	}

	return ReactivateUserOutput{Status: UserReactivated, User: user}
}

func (this *ReactivateUserUseCase) findUser(ctx context.Context, input ReactivateUserInput) (*model.User, bool) {
	if input.UserUUID != "" {
		return this.userRepository.FindByUUID(ctx, input.UserUUID)
	}

	return this.userRepository.FindByID(ctx, input.UserID)
}

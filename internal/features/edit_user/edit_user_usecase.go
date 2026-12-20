package edit_user

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type EditUserStatus int

const (
	UserEdited EditUserStatus = iota
	UserFound
	EmailInvalid
	PermissionInvalid
	EmailAlreadyInUse
	UserNotFound
	TargetIsTheAdmin
)

type EditUserInput struct {
	UserID     int64
	UserUUID   string
	Email      string
	Permission string
}

type EditUserOutput struct {
	Status EditUserStatus
	User   *model.User
}

type FindUserOutput struct {
	Status EditUserStatus
	User   *model.User
}

type EditUserUseCase struct {
	userRepository *repository.UserRepository
}

func NewEditUserUseCase(userRepository *repository.UserRepository) *EditUserUseCase {
	return &EditUserUseCase{userRepository: userRepository}
}

func (this *EditUserUseCase) FindUser(ctx context.Context, userID int64) FindUserOutput {
	return targetOf(this.userRepository.FindByID(ctx, userID))
}

func targetOf(user *model.User, found bool) FindUserOutput {
	if !found {
		return FindUserOutput{Status: UserNotFound}
	}

	if user.Permission == model.PermissionAdmin {
		return FindUserOutput{Status: TargetIsTheAdmin}
	}

	return FindUserOutput{Status: UserFound, User: user}
}

func (this *EditUserUseCase) Execute(ctx context.Context, input EditUserInput) EditUserOutput {
	target := targetOf(this.findUser(ctx, input))
	if target.Status != UserFound {
		return EditUserOutput{Status: target.Status}
	}

	if validations.Email(input.Email) != nil {
		return EditUserOutput{Status: EmailInvalid, User: target.User}
	}

	permission := model.Permission(input.Permission)
	if !permission.IsGrantable() {
		return EditUserOutput{Status: PermissionInvalid, User: target.User}
	}

	updated, conflict := this.userRepository.UpdateEmailAndPermission(ctx, target.User.ID, input.Email, permission)
	if conflict {
		return EditUserOutput{Status: EmailAlreadyInUse, User: target.User}
	}

	if !updated {
		return EditUserOutput{Status: UserNotFound}
	}

	return EditUserOutput{Status: UserEdited, User: target.User}
}

func (this *EditUserUseCase) findUser(ctx context.Context, input EditUserInput) (*model.User, bool) {
	if input.UserUUID != "" {
		return this.userRepository.FindByUUID(ctx, input.UserUUID)
	}

	return this.userRepository.FindByID(ctx, input.UserID)
}

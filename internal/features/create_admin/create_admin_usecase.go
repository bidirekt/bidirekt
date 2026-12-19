package create_admin

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/passwords"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type CreateAdminStatus int

const (
	AdminCreated CreateAdminStatus = iota
	AdminAlreadyCreated
	EmailInvalid
	PasswordHashInvalid
	AnotherAdminExists
	EmailTakenByAnotherUser
)

type CreateAdminInput struct {
	Email        string
	PasswordHash string
}

type CreateAdminOutput struct {
	Status CreateAdminStatus
	User   *model.User
}

type CreateAdminUseCase struct {
	userRepository *repository.UserRepository
}

func NewCreateAdminUseCase(userRepository *repository.UserRepository) *CreateAdminUseCase {
	return &CreateAdminUseCase{userRepository: userRepository}
}

func (this *CreateAdminUseCase) Execute(ctx context.Context, input CreateAdminInput) CreateAdminOutput {
	if validations.Email(input.Email) != nil {
		return CreateAdminOutput{Status: EmailInvalid}
	}

	if !passwords.IsHash(input.PasswordHash) {
		return CreateAdminOutput{Status: PasswordHashInvalid}
	}

	admin := &model.User{Email: input.Email}
	if this.userRepository.CreateAdmin(ctx, admin, input.PasswordHash) {
		return CreateAdminOutput{Status: AdminCreated, User: admin}
	}

	existing, found := this.userRepository.FindByEmail(ctx, input.Email)
	if found && existing.Permission == model.PermissionAdmin {
		return CreateAdminOutput{Status: AdminAlreadyCreated, User: existing}
	}

	if this.userRepository.AdminExists(ctx) {
		return CreateAdminOutput{Status: AnotherAdminExists}
	}

	return CreateAdminOutput{Status: EmailTakenByAnotherUser}
}

package set_initial_password

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/passwords"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type SetInitialPasswordStatus int

const (
	PasswordSet SetInitialPasswordStatus = iota
	AdminNotFound
	PasswordAlreadySet
	PasswordInvalid
)

type SetInitialPasswordInput struct {
	Email    string
	Password string
}

type SetInitialPasswordOutput struct {
	Status SetInitialPasswordStatus
	Email  string
}

type SetInitialPasswordUseCase struct {
	userRepository *repository.UserRepository
}

func NewSetInitialPasswordUseCase(userRepository *repository.UserRepository) *SetInitialPasswordUseCase {
	return &SetInitialPasswordUseCase{userRepository: userRepository}
}

func (this *SetInitialPasswordUseCase) Execute(ctx context.Context, input SetInitialPasswordInput) (SetInitialPasswordOutput, error) {
	admin, found := this.userRepository.FindByEmail(ctx, input.Email)
	if !found || admin.Permission != model.PermissionAdmin {
		return SetInitialPasswordOutput{Status: AdminNotFound}, nil
	}

	if admin.PasswordHash.Valid {
		return SetInitialPasswordOutput{Status: PasswordAlreadySet}, nil
	}

	if validations.Password(input.Password) != nil {
		return SetInitialPasswordOutput{Status: PasswordInvalid}, nil
	}

	passwordHash, err := passwords.Hash(input.Password)
	if err != nil {
		return SetInitialPasswordOutput{}, err
	}

	if !this.userRepository.SetInitialPassword(ctx, admin.ID, passwordHash) {
		return SetInitialPasswordOutput{Status: PasswordAlreadySet}, nil
	}

	return SetInitialPasswordOutput{Status: PasswordSet, Email: admin.Email}, nil
}

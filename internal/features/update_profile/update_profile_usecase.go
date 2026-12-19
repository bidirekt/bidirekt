package update_profile

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/passwords"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type UpdateProfileStatus int

const (
	PasswordChanged UpdateProfileStatus = iota
	CurrentPasswordWrong
	PasswordInvalid
)

type UpdateProfileInput struct {
	UserID            int64
	KeptSessionIDHash []byte
	CurrentPassword   string
	NewPassword       string
}

type UpdateProfileOutput struct {
	Status UpdateProfileStatus
}

type UpdateProfileUseCase struct {
	userRepository *repository.UserRepository
}

func NewUpdateProfileUseCase(userRepository *repository.UserRepository) *UpdateProfileUseCase {
	return &UpdateProfileUseCase{userRepository: userRepository}
}

func (this *UpdateProfileUseCase) Execute(ctx context.Context, input UpdateProfileInput) (UpdateProfileOutput, error) {
	user, found := this.userRepository.FindByID(ctx, input.UserID)
	if !found || !passwords.Verify(input.CurrentPassword, user.PasswordHash.String) {
		return UpdateProfileOutput{Status: CurrentPasswordWrong}, nil
	}

	if validations.Password(input.NewPassword) != nil {
		return UpdateProfileOutput{Status: PasswordInvalid}, nil
	}

	passwordHash, err := passwords.Hash(input.NewPassword)
	if err != nil {
		return UpdateProfileOutput{}, err
	}

	if !this.userRepository.ChangePasswordKeepingSession(ctx, user.ID, user.PasswordHash.String, passwordHash, input.KeptSessionIDHash) {
		return UpdateProfileOutput{Status: CurrentPasswordWrong}, nil
	}

	return UpdateProfileOutput{Status: PasswordChanged}, nil
}

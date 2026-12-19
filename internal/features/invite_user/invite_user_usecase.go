package invite_user

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type InviteUserStatus int

const (
	UserInvited InviteUserStatus = iota
	EmailInvalid
	PermissionInvalid
	EmailAlreadyInUse
)

type InviteUserInput struct {
	Email      string
	Permission string
}

type InviteUserOutput struct {
	Status    InviteUserStatus
	Link      string
	ExpiresAt time.Time
}

type InviteUserUseCase struct {
	userRepository *repository.UserRepository
	publicURL      string
}

func NewInviteUserUseCase(userRepository *repository.UserRepository, publicURL string) *InviteUserUseCase {
	return &InviteUserUseCase{userRepository: userRepository, publicURL: publicURL}
}

func (this *InviteUserUseCase) Execute(ctx context.Context, input InviteUserInput) (InviteUserOutput, error) {
	if validations.Email(input.Email) != nil {
		return InviteUserOutput{Status: EmailInvalid}, nil
	}

	permission := model.Permission(input.Permission)
	if !permission.IsGrantable() {
		return InviteUserOutput{Status: PermissionInvalid}, nil
	}

	link, url, err := onetimelinks.New(this.publicURL, time.Now())
	if err != nil {
		return InviteUserOutput{}, err
	}

	link.Purpose = model.LinkPurposeInvite
	if !this.userRepository.CreateInvited(ctx, &model.User{Email: input.Email, Permission: permission}, link) {
		return InviteUserOutput{Status: EmailAlreadyInUse}, nil
	}

	return InviteUserOutput{Status: UserInvited, Link: url, ExpiresAt: link.ExpiresAt}, nil
}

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
	Email            string
	Permission       string
	CreateLinkAnswer bool
}

// InviteUserOutput carries the invited User, or the one already holding the email when EmailAlreadyInUse.
type InviteUserOutput struct {
	Status    InviteUserStatus
	User      *model.User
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

	link, token, err := onetimelinks.New(time.Now())
	if err != nil {
		return InviteUserOutput{}, err
	}

	link.Purpose = model.LinkPurposeInvite
	user := &model.User{Email: input.Email, Permission: permission}
	if !this.userRepository.CreateInvited(ctx, user, link) {
		existing, _ := this.userRepository.FindByEmail(ctx, input.Email)
		return InviteUserOutput{Status: EmailAlreadyInUse, User: existing}, nil
	}

	output := InviteUserOutput{Status: UserInvited, User: user, ExpiresAt: link.ExpiresAt}
	if input.CreateLinkAnswer {
		output.Link = onetimelinks.SetPasswordURL(this.publicURL, token)
	}

	return output, nil
}

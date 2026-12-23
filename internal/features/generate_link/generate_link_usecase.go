package generate_link

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type GenerateLinkStatus int

const (
	LinkGenerated GenerateLinkStatus = iota
	UserNotFound
	UserDeactivated
	TargetIsTheAdmin
)

type GenerateLinkInput struct {
	UserID   int64
	UserUUID string
}

type GenerateLinkOutput struct {
	Status           GenerateLinkStatus
	Email            string
	Purpose          model.LinkPurpose
	Link             string
	ExpiresAt        time.Time
	ReplacedOpenLink bool
}

type GenerateLinkUseCase struct {
	userRepository *repository.UserRepository
	linkRepository *repository.OneTimeLinkRepository
	publicURL      string
}

func NewGenerateLinkUseCase(userRepository *repository.UserRepository, linkRepository *repository.OneTimeLinkRepository, publicURL string) *GenerateLinkUseCase {
	return &GenerateLinkUseCase{userRepository: userRepository, linkRepository: linkRepository, publicURL: publicURL}
}

func (this *GenerateLinkUseCase) Execute(ctx context.Context, input GenerateLinkInput) (GenerateLinkOutput, error) {
	user, found := this.findUser(ctx, input)
	if !found {
		return GenerateLinkOutput{Status: UserNotFound}, nil
	}

	if user.Permission == model.PermissionAdmin {
		return GenerateLinkOutput{Status: TargetIsTheAdmin}, nil
	}

	link, token, err := onetimelinks.New(time.Now())
	if err != nil {
		return GenerateLinkOutput{}, err
	}

	link.UserID = user.ID
	result := this.linkRepository.ReplaceOpen(ctx, link)
	switch result.Outcome {
	case repository.LinkUserNotFound:
		return GenerateLinkOutput{Status: UserNotFound}, nil
	case repository.LinkUserDeactivated:
		return GenerateLinkOutput{Status: UserDeactivated, Email: result.Email}, nil
	}

	return GenerateLinkOutput{
		Status:           LinkGenerated,
		Email:            result.Email,
		Purpose:          link.Purpose,
		Link:             onetimelinks.SetPasswordURL(this.publicURL, token),
		ExpiresAt:        link.ExpiresAt,
		ReplacedOpenLink: result.ReplacedUsable,
	}, nil
}

func (this *GenerateLinkUseCase) findUser(ctx context.Context, input GenerateLinkInput) (*model.User, bool) {
	if input.UserUUID != "" {
		return this.userRepository.FindByUUID(ctx, input.UserUUID)
	}

	return this.userRepository.FindByID(ctx, input.UserID)
}

package generate_link

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const linkLifetime = 24 * time.Hour

type GenerateLinkStatus int

const (
	LinkGenerated GenerateLinkStatus = iota
	UserNotFound
	UserDeactivated
	TargetIsTheAdmin
)

type GenerateLinkInput struct {
	UserID int64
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
	if user, found := this.userRepository.FindByID(ctx, input.UserID); found && user.Permission == model.PermissionAdmin {
		return GenerateLinkOutput{Status: TargetIsTheAdmin}, nil
	}

	token, err := tokens.Random()
	if err != nil {
		return GenerateLinkOutput{}, err
	}

	link := &model.OneTimeLink{
		TokenHash: tokens.Hash(token),
		UserID:    input.UserID,
		ExpiresAt: time.Now().Add(linkLifetime),
	}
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
		Link:             this.publicURL + setPasswordPath + token,
		ExpiresAt:        link.ExpiresAt,
		ReplacedOpenLink: result.ReplacedUsable,
	}, nil
}

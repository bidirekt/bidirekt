package request_password_reset

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type RequestPasswordResetStatus int

const (
	ResetRequested RequestPasswordResetStatus = iota
	ResetIgnored
)

type RequestPasswordResetInput struct {
	Email string
}

type RequestPasswordResetOutput struct {
	Status RequestPasswordResetStatus
}

type RequestPasswordResetUseCase struct {
	userRepository *repository.UserRepository
	linkRepository *repository.OneTimeLinkRepository
	publicURL      string
}

func NewRequestPasswordResetUseCase(
	userRepository *repository.UserRepository,
	linkRepository *repository.OneTimeLinkRepository,
	publicURL string,
) *RequestPasswordResetUseCase {
	return &RequestPasswordResetUseCase{userRepository: userRepository, linkRepository: linkRepository, publicURL: publicURL}
}

func (this *RequestPasswordResetUseCase) Execute(ctx context.Context, input RequestPasswordResetInput) (RequestPasswordResetOutput, error) {
	user, found := this.userRepository.FindByEmail(ctx, input.Email)
	if !found || user.State() == model.UserDeactivated {
		return RequestPasswordResetOutput{Status: ResetIgnored}, nil
	}

	link, _, err := onetimelinks.New(this.publicURL, time.Now())
	if err != nil {
		return RequestPasswordResetOutput{}, err
	}

	link.UserID = user.ID
	if this.linkRepository.ReplaceOpenForPasswordReset(ctx, link).Outcome != repository.OpenLinkReplaced {
		return RequestPasswordResetOutput{Status: ResetIgnored}, nil
	}

	return RequestPasswordResetOutput{Status: ResetRequested}, nil
}

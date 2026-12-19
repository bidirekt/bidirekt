package issue_link

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type IssueLinkStatus int

const (
	LinkIssued IssueLinkStatus = iota
	LinkGone
)

type IssueLinkInput struct {
	LinkID int64
}

type IssueLinkOutput struct {
	Status IssueLinkStatus
	Token  string
}

type IssueLinkUseCase struct {
	linkRepository *repository.OneTimeLinkRepository
}

func NewIssueLinkUseCase(linkRepository *repository.OneTimeLinkRepository) *IssueLinkUseCase {
	return &IssueLinkUseCase{linkRepository: linkRepository}
}

func (this *IssueLinkUseCase) Execute(ctx context.Context, input IssueLinkInput) (IssueLinkOutput, error) {
	token, tokenHash, err := onetimelinks.NewToken()
	if err != nil {
		return IssueLinkOutput{}, err
	}

	if !this.linkRepository.ReissueToken(ctx, input.LinkID, tokenHash) {
		return IssueLinkOutput{Status: LinkGone}, nil
	}

	return IssueLinkOutput{Status: LinkIssued, Token: token}, nil
}

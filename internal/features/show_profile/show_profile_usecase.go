package show_profile

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ShowProfileStatus int

const (
	ProfileShown ShowProfileStatus = iota
)

type ShowProfileInput struct {
	UserID int64
	Page   int64
}

type ShowProfileOutput struct {
	Status ShowProfileStatus
	Keys   []*model.APIKey
	Total  int
}

type ShowProfileUseCase struct {
	apiKeyRepository *repository.APIKeyRepository
}

func NewShowProfileUseCase(apiKeyRepository *repository.APIKeyRepository) *ShowProfileUseCase {
	return &ShowProfileUseCase{apiKeyRepository: apiKeyRepository}
}

func (this *ShowProfileUseCase) Execute(ctx context.Context, input ShowProfileInput) ShowProfileOutput {
	keys, total := this.apiKeyRepository.ListByUser(ctx, input.UserID, pages.PageSize, pages.Offset(input.Page))

	return ShowProfileOutput{Status: ProfileShown, Keys: keys, Total: total}
}

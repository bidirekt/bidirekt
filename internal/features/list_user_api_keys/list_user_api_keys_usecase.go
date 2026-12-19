package list_user_api_keys

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ListUserAPIKeysStatus int

const (
	APIKeysListed ListUserAPIKeysStatus = iota
	UserNotFound
	TargetIsTheAdmin
)

type ListUserAPIKeysInput struct {
	UserID   int64
	UserUUID string
	Page     int64
}

type ListUserAPIKeysOutput struct {
	Status ListUserAPIKeysStatus
	User   *model.User
	Keys   []*model.APIKey
	Total  int
}

type ListUserAPIKeysUseCase struct {
	userRepository   *repository.UserRepository
	apiKeyRepository *repository.APIKeyRepository
}

func NewListUserAPIKeysUseCase(
	userRepository *repository.UserRepository,
	apiKeyRepository *repository.APIKeyRepository,
) *ListUserAPIKeysUseCase {
	return &ListUserAPIKeysUseCase{userRepository: userRepository, apiKeyRepository: apiKeyRepository}
}

func (this *ListUserAPIKeysUseCase) Execute(ctx context.Context, input ListUserAPIKeysInput) ListUserAPIKeysOutput {
	user, found := this.findUser(ctx, input)
	if !found {
		return ListUserAPIKeysOutput{Status: UserNotFound}
	}

	if user.Permission == model.PermissionAdmin {
		return ListUserAPIKeysOutput{Status: TargetIsTheAdmin}
	}

	keys, total := this.apiKeyRepository.ListByUser(ctx, user.ID, pages.PageSize, pages.Offset(input.Page))

	return ListUserAPIKeysOutput{Status: APIKeysListed, User: user, Keys: keys, Total: total}
}

func (this *ListUserAPIKeysUseCase) findUser(ctx context.Context, input ListUserAPIKeysInput) (*model.User, bool) {
	if input.UserUUID != "" {
		return this.userRepository.FindByUUID(ctx, input.UserUUID)
	}

	return this.userRepository.FindByID(ctx, input.UserID)
}

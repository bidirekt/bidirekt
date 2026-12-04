package revoke_user_api_key

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type RevokeUserAPIKeyStatus int

const (
	APIKeyRevoked RevokeUserAPIKeyStatus = iota
	APIKeyNotFound
	UserNotFound
	TargetIsTheAdmin
	APIKeyFound
	UserFound
)

type RevokeUserAPIKeyInput struct {
	UserID   int64
	APIKeyID int64
}

type RevokeUserAPIKeyOutput struct {
	Status RevokeUserAPIKeyStatus
	Name   string
	Email  string
}

type RevokeUserAPIKeyUseCase struct {
	userRepository   *repository.UserRepository
	apiKeyRepository *repository.APIKeyRepository
}

func NewRevokeUserAPIKeyUseCase(
	userRepository *repository.UserRepository,
	apiKeyRepository *repository.APIKeyRepository,
) *RevokeUserAPIKeyUseCase {
	return &RevokeUserAPIKeyUseCase{userRepository: userRepository, apiKeyRepository: apiKeyRepository}
}

func (this *RevokeUserAPIKeyUseCase) FindAPIKey(ctx context.Context, input RevokeUserAPIKeyInput) RevokeUserAPIKeyOutput {
	user, status := this.findTarget(ctx, input.UserID)
	if status != UserFound {
		return RevokeUserAPIKeyOutput{Status: status}
	}

	key, found := this.apiKeyRepository.FindByIDAndUser(ctx, input.APIKeyID, user.ID)
	if !found {
		return RevokeUserAPIKeyOutput{Status: APIKeyNotFound}
	}

	return RevokeUserAPIKeyOutput{Status: APIKeyFound, Name: key.Name, Email: user.Email}
}

func (this *RevokeUserAPIKeyUseCase) Execute(ctx context.Context, input RevokeUserAPIKeyInput) RevokeUserAPIKeyOutput {
	user, status := this.findTarget(ctx, input.UserID)
	if status != UserFound {
		return RevokeUserAPIKeyOutput{Status: status}
	}

	name, deleted := this.apiKeyRepository.DeleteByIDAndUser(ctx, input.APIKeyID, user.ID)
	if !deleted {
		return RevokeUserAPIKeyOutput{Status: APIKeyNotFound}
	}

	return RevokeUserAPIKeyOutput{Status: APIKeyRevoked, Name: name}
}

func (this *RevokeUserAPIKeyUseCase) findTarget(ctx context.Context, userID int64) (*model.User, RevokeUserAPIKeyStatus) {
	user, found := this.userRepository.FindByID(ctx, userID)
	if !found {
		return nil, UserNotFound
	}

	if user.Permission == model.PermissionAdmin {
		return nil, TargetIsTheAdmin
	}

	return user, UserFound
}

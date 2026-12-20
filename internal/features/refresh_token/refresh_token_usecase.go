package refresh_token

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type RefreshTokenStatus int

const (
	TokenRefreshed RefreshTokenStatus = iota
	RefreshTokenInvalid
)

type RefreshTokenInput struct {
	RefreshToken string
}

type RefreshTokenOutput struct {
	Status        RefreshTokenStatus
	UserID        int64
	SessionIDHash []byte
}

type RefreshTokenUseCase struct {
	sessionRepository *repository.SessionRepository
	userRepository    *repository.UserRepository
}

func NewRefreshTokenUseCase(sessionRepository *repository.SessionRepository, userRepository *repository.UserRepository) *RefreshTokenUseCase {
	return &RefreshTokenUseCase{sessionRepository: sessionRepository, userRepository: userRepository}
}

func (this *RefreshTokenUseCase) Execute(ctx context.Context, input RefreshTokenInput) RefreshTokenOutput {
	idHash := tokens.Hash(input.RefreshToken)
	session, found := this.sessionRepository.FindRefreshByIDHash(ctx, idHash)
	if !found {
		return RefreshTokenOutput{Status: RefreshTokenInvalid}
	}

	if session.IsExpiredAt(time.Now()) {
		this.sessionRepository.Delete(ctx, idHash, model.SessionRefresh)
		return RefreshTokenOutput{Status: RefreshTokenInvalid}
	}

	user, found := this.userRepository.FindByID(ctx, session.UserID)
	if !found || user.State() != model.UserActive {
		return RefreshTokenOutput{Status: RefreshTokenInvalid}
	}

	this.sessionRepository.MarkSeen(ctx, idHash)

	return RefreshTokenOutput{Status: TokenRefreshed, UserID: user.ID, SessionIDHash: idHash}
}

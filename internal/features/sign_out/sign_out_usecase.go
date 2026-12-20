package sign_out

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type SignOutStatus int

const (
	SignedOut SignOutStatus = iota
)

type SignOutInput struct {
	SessionIDHash []byte
	Kind          model.SessionKind
}

type SignOutOutput struct {
	Status SignOutStatus
}

type SignOutUseCase struct {
	sessionRepository *repository.SessionRepository
}

func NewSignOutUseCase(sessionRepository *repository.SessionRepository) *SignOutUseCase {
	return &SignOutUseCase{sessionRepository: sessionRepository}
}

func (this *SignOutUseCase) Execute(ctx context.Context, input SignOutInput) SignOutOutput {
	this.sessionRepository.Delete(ctx, input.SessionIDHash, input.Kind)

	return SignOutOutput{Status: SignedOut}
}

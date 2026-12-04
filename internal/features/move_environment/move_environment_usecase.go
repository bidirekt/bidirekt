package move_environment

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/repository"
)

type MoveEnvironmentStatus int

const (
	EnvironmentMoved MoveEnvironmentStatus = iota
	EnvironmentNotFound
)

type MoveEnvironmentDirection int

const (
	MoveUp MoveEnvironmentDirection = iota
	MoveDown
)

type MoveEnvironmentInput struct {
	ID        int64
	Direction MoveEnvironmentDirection
}

type MoveEnvironmentOutput struct {
	Status MoveEnvironmentStatus
}

type MoveEnvironmentUseCase struct {
	environmentRepository *repository.EnvironmentRepository
}

func NewMoveEnvironmentUseCase(environmentRepository *repository.EnvironmentRepository) *MoveEnvironmentUseCase {
	return &MoveEnvironmentUseCase{environmentRepository: environmentRepository}
}

func (this *MoveEnvironmentUseCase) Execute(ctx context.Context, input MoveEnvironmentInput) MoveEnvironmentOutput {
	move := this.environmentRepository.MoveDown
	if input.Direction == MoveUp {
		move = this.environmentRepository.MoveUp
	}

	if !move(ctx, input.ID) {
		return MoveEnvironmentOutput{Status: EnvironmentNotFound}
	}

	return MoveEnvironmentOutput{Status: EnvironmentMoved}
}

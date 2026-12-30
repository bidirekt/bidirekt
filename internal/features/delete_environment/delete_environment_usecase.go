package delete_environment

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type DeleteEnvironmentStatus int

const (
	EnvironmentDeleted DeleteEnvironmentStatus = iota
	EnvironmentNotFound
	EnvironmentInUse
	EnvironmentUnused
)

type DeleteEnvironmentInput struct {
	ID int64
}

type DeleteEnvironmentOutput struct {
	Status DeleteEnvironmentStatus
	Header *model.EnvironmentHeader
	// Running has everything that runs in the environment, and is empty unless the Status is EnvironmentInUse.
	Running []model.RunningParticipant
}

type DeleteEnvironmentUseCase struct {
	environmentRepository       *repository.EnvironmentRepository
	environmentHeaderRepository *repository.EnvironmentHeaderRepository
	environmentPageRepository   *repository.EnvironmentPageRepository
}

func NewDeleteEnvironmentUseCase(
	environmentRepository *repository.EnvironmentRepository,
	environmentHeaderRepository *repository.EnvironmentHeaderRepository,
	environmentPageRepository *repository.EnvironmentPageRepository,
) *DeleteEnvironmentUseCase {
	return &DeleteEnvironmentUseCase{
		environmentRepository:       environmentRepository,
		environmentHeaderRepository: environmentHeaderRepository,
		environmentPageRepository:   environmentPageRepository,
	}
}

// FindDeletion answers what the environment has and what runs there, and deletes nothing.
func (this *DeleteEnvironmentUseCase) FindDeletion(ctx context.Context, input DeleteEnvironmentInput) DeleteEnvironmentOutput {
	header, found := this.environmentHeaderRepository.Find(ctx, input.ID)
	if !found {
		return DeleteEnvironmentOutput{Status: EnvironmentNotFound}
	}

	running := this.environmentPageRepository.ListEveryRunning(ctx, input.ID)
	if len(running) > 0 {
		return DeleteEnvironmentOutput{Status: EnvironmentInUse, Header: header, Running: running}
	}

	return DeleteEnvironmentOutput{Status: EnvironmentUnused, Header: header}
}

func (this *DeleteEnvironmentUseCase) Execute(ctx context.Context, input DeleteEnvironmentInput) DeleteEnvironmentOutput {
	output := this.FindDeletion(ctx, input)
	if output.Status != EnvironmentUnused {
		return output
	}

	switch this.environmentRepository.Delete(ctx, input.ID) {
	case repository.DeleteEnvironmentNotFound:
		return DeleteEnvironmentOutput{Status: EnvironmentNotFound}
	case repository.DeleteEnvironmentInUse:
		// Something was deployed there after the question, so the question is asked again.
		return this.Execute(ctx, input)
	}

	output.Status = EnvironmentDeleted

	return output
}

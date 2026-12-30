package rename_environment

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type RenameEnvironmentStatus int

const (
	EnvironmentRenamed RenameEnvironmentStatus = iota
	EnvironmentInvalidInput
	EnvironmentNotFound
	EnvironmentAlreadyExists
	EnvironmentFound
)

type RenameEnvironmentByNameInput struct {
	OldName string
	NewName string
}

type RenameEnvironmentByIDInput struct {
	ID      int64
	NewName string
}

type RenameEnvironmentOutput struct {
	Status RenameEnvironmentStatus
}

type FindEnvironmentOutput struct {
	Status      RenameEnvironmentStatus
	Environment *model.Environment
}

type RenameEnvironmentUseCase struct {
	environmentRepository *repository.EnvironmentRepository
}

func NewRenameEnvironmentUseCase(environmentRepository *repository.EnvironmentRepository) *RenameEnvironmentUseCase {
	return &RenameEnvironmentUseCase{environmentRepository: environmentRepository}
}

func (this *RenameEnvironmentUseCase) RenameByName(ctx context.Context, input RenameEnvironmentByNameInput) RenameEnvironmentOutput {
	if validations.UnpaddedValue(input.OldName) != nil || validations.UnpaddedValue(input.NewName) != nil {
		return RenameEnvironmentOutput{Status: EnvironmentInvalidInput}
	}

	environment, found := this.environmentRepository.FindByName(ctx, input.OldName)
	if !found {
		return RenameEnvironmentOutput{Status: EnvironmentNotFound}
	}

	return this.RenameByID(ctx, RenameEnvironmentByIDInput{ID: environment.ID, NewName: input.NewName})
}

func (this *RenameEnvironmentUseCase) FindEnvironment(ctx context.Context, id int64) FindEnvironmentOutput {
	environment, found := this.environmentRepository.FindByID(ctx, id)
	if !found {
		return FindEnvironmentOutput{Status: EnvironmentNotFound}
	}

	return FindEnvironmentOutput{Status: EnvironmentFound, Environment: environment}
}

func (this *RenameEnvironmentUseCase) RenameByID(ctx context.Context, input RenameEnvironmentByIDInput) RenameEnvironmentOutput {
	if validations.UnpaddedValue(input.NewName) != nil {
		return RenameEnvironmentOutput{Status: EnvironmentInvalidInput}
	}

	found, conflict := this.environmentRepository.RenameByID(ctx, input.ID, input.NewName)
	if conflict {
		return RenameEnvironmentOutput{Status: EnvironmentAlreadyExists}
	}

	if !found {
		return RenameEnvironmentOutput{Status: EnvironmentNotFound}
	}

	return RenameEnvironmentOutput{Status: EnvironmentRenamed}
}

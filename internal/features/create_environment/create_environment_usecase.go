package create_environment

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type CreateEnvironmentStatus int

const (
	EnvironmentCreated CreateEnvironmentStatus = iota
	EnvironmentAlreadyExists
	EnvironmentAfterNotFound
)

type CreateEnvironmentInput struct {
	Environment string
	After       string
}

type CreateEnvironmentOutput struct {
	Status CreateEnvironmentStatus
	ID     int64
}

type CreateEnvironmentUseCase struct {
	environmentRepository *repository.EnvironmentRepository
}

func NewCreateEnvironmentUseCase(environmentRepository *repository.EnvironmentRepository) *CreateEnvironmentUseCase {
	return &CreateEnvironmentUseCase{environmentRepository: environmentRepository}
}

func (this *CreateEnvironmentUseCase) Execute(ctx context.Context, input CreateEnvironmentInput) CreateEnvironmentOutput {
	environment := model.NewEnvironment(input.Environment)

	switch this.environmentRepository.Create(ctx, environment, input.After) {
	case repository.EnvironmentExists:
		return CreateEnvironmentOutput{Status: EnvironmentAlreadyExists}
	case repository.EnvironmentAfterNotFound:
		return CreateEnvironmentOutput{Status: EnvironmentAfterNotFound}
	}

	return CreateEnvironmentOutput{Status: EnvironmentCreated, ID: environment.ID}
}

func (this *CreateEnvironmentUseCase) ListEnvironmentNames(ctx context.Context) []string {
	return this.environmentRepository.ListNames(ctx)
}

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
	RenamePossible
	EnvironmentNotFound
	EnvironmentInUse
	NewNameInvalid
	NewNameIsCurrent
	NewNameTaken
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
	Status      RenameEnvironmentStatus
	Environment *model.Environment
	// Running has everything that runs in the environment, and is empty unless the Status is EnvironmentInUse.
	Running []model.RunningParticipant
}

type RenameEnvironmentUseCase struct {
	environmentRepository     *repository.EnvironmentRepository
	environmentPageRepository *repository.EnvironmentPageRepository
}

func NewRenameEnvironmentUseCase(
	environmentRepository *repository.EnvironmentRepository,
	environmentPageRepository *repository.EnvironmentPageRepository,
) *RenameEnvironmentUseCase {
	return &RenameEnvironmentUseCase{environmentRepository: environmentRepository, environmentPageRepository: environmentPageRepository}
}

// FindEnvironment answers whether the environment can be renamed at all, whatever the new name.
func (this *RenameEnvironmentUseCase) FindEnvironment(ctx context.Context, id int64) RenameEnvironmentOutput {
	environment, found := this.environmentRepository.FindByID(ctx, id)
	if !found {
		return RenameEnvironmentOutput{Status: EnvironmentNotFound}
	}

	running := this.environmentPageRepository.ListEveryRunning(ctx, id)
	if len(running) > 0 {
		return RenameEnvironmentOutput{Status: EnvironmentInUse, Environment: environment, Running: running}
	}

	return RenameEnvironmentOutput{Status: RenamePossible, Environment: environment}
}

// FindRename answers whether the environment can take the new name, and renames nothing.
func (this *RenameEnvironmentUseCase) FindRename(ctx context.Context, input RenameEnvironmentByIDInput) RenameEnvironmentOutput {
	output := this.FindEnvironment(ctx, input.ID)
	if output.Status != RenamePossible {
		return output
	}

	output.Status = this.newNameStatus(ctx, output.Environment, input.NewName)

	return output
}

func (this *RenameEnvironmentUseCase) RenameByName(ctx context.Context, input RenameEnvironmentByNameInput) RenameEnvironmentOutput {
	environment, found := this.environmentRepository.FindByName(ctx, input.OldName)
	if !found {
		return RenameEnvironmentOutput{Status: EnvironmentNotFound}
	}

	return this.RenameByID(ctx, RenameEnvironmentByIDInput{ID: environment.ID, NewName: input.NewName})
}

func (this *RenameEnvironmentUseCase) RenameByID(ctx context.Context, input RenameEnvironmentByIDInput) RenameEnvironmentOutput {
	output := this.FindRename(ctx, input)
	if output.Status != RenamePossible {
		return output
	}

	switch this.environmentRepository.Rename(ctx, output.Environment, input.NewName) {
	case repository.RenameEnvironmentNotFound:
		return RenameEnvironmentOutput{Status: EnvironmentNotFound}
	case repository.RenameEnvironmentInUse:
		// Something was deployed there after the question, so the question is asked again.
		return this.RenameByID(ctx, input)
	case repository.RenameEnvironmentNameTaken:
		output.Status = NewNameTaken
		return output
	}

	output.Status = EnvironmentRenamed

	return output
}

func (this *RenameEnvironmentUseCase) newNameStatus(ctx context.Context, environment *model.Environment, newName string) RenameEnvironmentStatus {
	if newName == environment.Name {
		return NewNameIsCurrent
	}

	if validations.UnpaddedValue(newName) != nil {
		return NewNameInvalid
	}

	if _, taken := this.environmentRepository.FindByName(ctx, newName); taken {
		return NewNameTaken
	}

	return RenamePossible
}

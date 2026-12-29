package delete_participant

import (
	"context"
	"maps"
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type DeleteParticipantStatus int

const (
	ParticipantDeleted DeleteParticipantStatus = iota
	ParticipantNotFound
	ParticipantInUse
	ParticipantUnused
)

type DeleteParticipantInput struct {
	Participant string
}

type DeleteParticipantOutput struct {
	Status DeleteParticipantStatus
	Header *model.ParticipantHeader
	// Environments are those where the participant runs.
	Environments []string
	Dependents   []model.ParticipantDependent
	BrokenGraphs []compatibility_checker.BrokenComposition
}

type DeleteParticipantUseCase struct {
	participantRepository         *repository.ParticipantRepository
	participantOverviewRepository *repository.ParticipantOverviewRepository
	participantDeletionRepository *repository.ParticipantDeletionRepository
	versionStateRepository        *repository.VersionStateRepository
	environmentRepository         *repository.EnvironmentRepository
	compatibilityChecker          *compatibility_checker.CompatibilityChecker
}

func NewDeleteParticipantUseCase(
	participantRepository *repository.ParticipantRepository,
	participantOverviewRepository *repository.ParticipantOverviewRepository,
	participantDeletionRepository *repository.ParticipantDeletionRepository,
	versionStateRepository *repository.VersionStateRepository,
	environmentRepository *repository.EnvironmentRepository,
	compatibilityChecker *compatibility_checker.CompatibilityChecker,
) *DeleteParticipantUseCase {
	return &DeleteParticipantUseCase{
		participantRepository:         participantRepository,
		participantOverviewRepository: participantOverviewRepository,
		participantDeletionRepository: participantDeletionRepository,
		versionStateRepository:        versionStateRepository,
		environmentRepository:         environmentRepository,
		compatibilityChecker:          compatibilityChecker,
	}
}

// FindDeletion answers what deleting the participant would remove and who depends on it, and deletes nothing.
func (this *DeleteParticipantUseCase) FindDeletion(ctx context.Context, input DeleteParticipantInput) DeleteParticipantOutput {
	header, found := this.participantOverviewRepository.FindHeader(ctx, input.Participant)
	if !found {
		return DeleteParticipantOutput{Status: ParticipantNotFound}
	}

	participant := &header.Participant
	environments := this.environmentRepository.List(ctx)
	removal := this.compatibilityChecker.CheckRemoval(ctx, participant, environments)

	output := DeleteParticipantOutput{
		Status:       ParticipantUnused,
		Header:       header,
		Environments: this.runningEnvironments(ctx, header),
		Dependents: toDependents(
			slices.Concat(this.participantDeletionRepository.ListDependents(ctx, participant), removal.Dependents),
			environments,
		),
		BrokenGraphs: removal.BrokenCompositions,
	}
	if len(output.Dependents) > 0 || len(output.BrokenGraphs) > 0 {
		output.Status = ParticipantInUse
	}

	return output
}

func (this *DeleteParticipantUseCase) Execute(ctx context.Context, input DeleteParticipantInput) DeleteParticipantOutput {
	output := this.FindDeletion(ctx, input)
	if output.Status != ParticipantUnused {
		return output
	}

	if !this.participantRepository.Delete(ctx, output.Header.Participant.ID) {
		return DeleteParticipantOutput{Status: ParticipantNotFound}
	}

	output.Status = ParticipantDeleted

	return output
}

func (this *DeleteParticipantUseCase) runningEnvironments(ctx context.Context, header *model.ParticipantHeader) []string {
	var running []string

	for _, state := range this.versionStateRepository.ListVersionStates(ctx, header.Participant.ID, header.LatestVersion.String) {
		if state.RunningVersion != "" {
			running = append(running, state.Environment.Name)
		}
	}

	return running
}

// toDependents merges the entries of each participant into one, by name, its environments in the order given.
func toDependents(found []model.ParticipantDependent, environments []model.Environment) []model.ParticipantDependent {
	byName := map[string]model.ParticipantDependent{}

	for _, each := range found {
		dependent := byName[each.Name]
		dependent.Name = each.Name
		dependent.NewestPublished = dependent.NewestPublished || each.NewestPublished
		dependent.Environments = append(dependent.Environments, each.Environments...)
		byName[each.Name] = dependent
	}

	dependents := make([]model.ParticipantDependent, 0, len(byName))

	for _, name := range slices.Sorted(maps.Keys(byName)) {
		dependent := byName[name]
		runsIn := dependent.Environments
		dependent.Environments = nil

		for _, environment := range environments {
			if slices.Contains(runsIn, environment.Name) {
				dependent.Environments = append(dependent.Environments, environment.Name)
			}
		}

		dependents = append(dependents, dependent)
	}

	return dependents
}

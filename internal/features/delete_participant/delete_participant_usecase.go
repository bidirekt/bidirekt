package delete_participant

import (
	"context"
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/participant_usage"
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
	// RunningIn has the state of each environment where the participant runs.
	RunningIn []model.VersionState
	Usage     participant_usage.Usage
}

type DeleteParticipantUseCase struct {
	participantRepository       *repository.ParticipantRepository
	participantHeaderRepository *repository.ParticipantHeaderRepository
	participantUsage            *participant_usage.ParticipantUsage
	versionStateRepository      *repository.VersionStateRepository
	environmentRepository       *repository.EnvironmentRepository
}

func NewDeleteParticipantUseCase(
	participantRepository *repository.ParticipantRepository,
	participantHeaderRepository *repository.ParticipantHeaderRepository,
	participantUsage *participant_usage.ParticipantUsage,
	versionStateRepository *repository.VersionStateRepository,
	environmentRepository *repository.EnvironmentRepository,
) *DeleteParticipantUseCase {
	return &DeleteParticipantUseCase{
		participantRepository:       participantRepository,
		participantHeaderRepository: participantHeaderRepository,
		participantUsage:            participantUsage,
		versionStateRepository:      versionStateRepository,
		environmentRepository:       environmentRepository,
	}
}

// FindDeletion answers what the participant has, where it runs and who depends on it, and deletes nothing. One that
// never published has nothing to lose, whoever names it.
func (this *DeleteParticipantUseCase) FindDeletion(ctx context.Context, input DeleteParticipantInput) DeleteParticipantOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.Participant)
	if !found {
		return DeleteParticipantOutput{Status: ParticipantNotFound}
	}

	output := DeleteParticipantOutput{Status: ParticipantUnused, Header: header}
	if header.Versions == 0 {
		return output
	}

	output.RunningIn = this.runningIn(ctx, header)
	output.Usage = this.participantUsage.Find(ctx, &header.Participant, this.environmentRepository.List(ctx))

	if len(output.RunningIn) > 0 || output.Usage.InUse() {
		output.Status = ParticipantInUse
	}

	return output
}

func (this *DeleteParticipantUseCase) Execute(ctx context.Context, input DeleteParticipantInput) DeleteParticipantOutput {
	output := this.FindDeletion(ctx, input)
	if output.Status != ParticipantUnused {
		return output
	}

	switch this.participantRepository.Delete(ctx, output.Header.Participant.ID) {
	case repository.DeleteParticipantNotFound:
		return DeleteParticipantOutput{Status: ParticipantNotFound}
	case repository.DeleteParticipantRuns:
		// It was deployed after the question, so the question is asked again.
		return this.Execute(ctx, input)
	}

	output.Status = ParticipantDeleted

	return output
}

func (this *DeleteParticipantUseCase) runningIn(ctx context.Context, header *model.ParticipantHeader) []model.VersionState {
	states := this.versionStateRepository.ListVersionStates(ctx, header.Participant.ID, header.LatestVersion.String)

	return slices.DeleteFunc(states, func(state model.VersionState) bool { return state.RunningVersion == "" })
}

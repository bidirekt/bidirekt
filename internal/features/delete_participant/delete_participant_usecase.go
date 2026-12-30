package delete_participant

import (
	"context"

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
	// Environments are those where the participant runs.
	Environments []string
	Usage        participant_usage.Usage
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

// FindDeletion answers what deleting the participant would remove and who depends on it, and deletes nothing.
func (this *DeleteParticipantUseCase) FindDeletion(ctx context.Context, input DeleteParticipantInput) DeleteParticipantOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.Participant)
	if !found {
		return DeleteParticipantOutput{Status: ParticipantNotFound}
	}

	output := DeleteParticipantOutput{
		Status:       ParticipantUnused,
		Header:       header,
		Environments: this.runningEnvironments(ctx, header),
		Usage:        this.participantUsage.Find(ctx, &header.Participant, this.environmentRepository.List(ctx)),
	}
	if output.Usage.InUse() {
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

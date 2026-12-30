package decommission_participant

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/contracts/participant_usage"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

type DecommissionParticipantStatus int

const (
	ParticipantDecommissioned DecommissionParticipantStatus = iota
	DecommissionPossible
	ParticipantNotFound
	EnvironmentNotFound
	ParticipantNeverRan
	ParticipantAlreadyDecommissioned
)

type DecommissionParticipantInput struct {
	Participant   string
	EnvironmentID int64
}

type DecommissionParticipantOutput struct {
	Status      DecommissionParticipantStatus
	Participant *model.Participant
	Environment *model.Environment
	// Version runs there. It is null after a reactivation, until the next deployment, and then nobody breaks.
	Version null.String
	Usage   participant_usage.Usage
}

type DecommissionParticipantUseCase struct {
	participantRepository  *repository.ParticipantRepository
	environmentRepository  *repository.EnvironmentRepository
	deploymentRepository   *repository.DeploymentRepository
	decommissionRepository *repository.DecommissionRepository
	participantUsage       *participant_usage.ParticipantUsage
}

func NewDecommissionParticipantUseCase(
	participantRepository *repository.ParticipantRepository,
	environmentRepository *repository.EnvironmentRepository,
	deploymentRepository *repository.DeploymentRepository,
	decommissionRepository *repository.DecommissionRepository,
	participantUsage *participant_usage.ParticipantUsage,
) *DecommissionParticipantUseCase {
	return &DecommissionParticipantUseCase{
		participantRepository:  participantRepository,
		environmentRepository:  environmentRepository,
		deploymentRepository:   deploymentRepository,
		decommissionRepository: decommissionRepository,
		participantUsage:       participantUsage,
	}
}

// FindDecommission answers who breaks if the participant is decommissioned there, and changes nothing.
func (this *DecommissionParticipantUseCase) FindDecommission(ctx context.Context, input DecommissionParticipantInput) DecommissionParticipantOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return DecommissionParticipantOutput{Status: ParticipantNotFound}
	}

	environment, exists := this.environmentRepository.FindByID(ctx, input.EnvironmentID)
	if !exists {
		return DecommissionParticipantOutput{Status: EnvironmentNotFound}
	}

	output := DecommissionParticipantOutput{Status: DecommissionPossible, Participant: participant, Environment: environment}

	if this.decommissionRepository.IsDecommissionedIn(ctx, participant.ID, environment.ID) {
		output.Status = ParticipantAlreadyDecommissioned
		return output
	}

	if version, _, running := this.deploymentRepository.CurrentDeploymentInEnv(ctx, participant.ID, environment.ID); running {
		output.Version = null.StringFrom(version)
		output.Usage = this.participantUsage.FindInEnvironment(ctx, participant, *environment)

		return output
	}

	if !this.decommissionRepository.RanIn(ctx, participant.ID, environment.ID) {
		output.Status = ParticipantNeverRan
	}

	return output
}

func (this *DecommissionParticipantUseCase) Execute(ctx context.Context, input DecommissionParticipantInput) DecommissionParticipantOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return DecommissionParticipantOutput{Status: ParticipantNotFound}
	}

	switch this.decommissionRepository.Decommission(ctx, participant, input.EnvironmentID) {
	case repository.DecommissionParticipantNotFound:
		return DecommissionParticipantOutput{Status: ParticipantNotFound}
	case repository.DecommissionEnvironmentNotFound:
		return DecommissionParticipantOutput{Status: EnvironmentNotFound}
	case repository.DecommissionNeverRan:
		return DecommissionParticipantOutput{Status: ParticipantNeverRan}
	case repository.DecommissionAlreadyExists:
		return DecommissionParticipantOutput{Status: ParticipantAlreadyDecommissioned}
	}

	return DecommissionParticipantOutput{Status: ParticipantDecommissioned}
}

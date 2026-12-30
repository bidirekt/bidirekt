package record_deployment

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type RecordDeploymentStatus int

const (
	DeploymentRecorded RecordDeploymentStatus = iota
	DeploymentRolledBack
	ParticipantNotFound
	VersionNotFound
	EnvironmentNotFound
	ParticipantDecommissioned
	ParticipantDecommissionedInEnvironment
)

type RecordDeploymentInput struct {
	Participant string
	Version     string
	Environment string
}

type RecordDeploymentOutput struct {
	Status RecordDeploymentStatus
}

type RecordDeploymentUseCase struct {
	deploymentRepository   *repository.DeploymentRepository
	participantRepository  *repository.ParticipantRepository
	environmentRepository  *repository.EnvironmentRepository
	decommissionRepository *repository.DecommissionRepository
}

func NewRecordDeploymentUseCase(
	deploymentRepository *repository.DeploymentRepository,
	participantRepository *repository.ParticipantRepository,
	environmentRepository *repository.EnvironmentRepository,
	decommissionRepository *repository.DecommissionRepository,
) *RecordDeploymentUseCase {
	return &RecordDeploymentUseCase{
		deploymentRepository:   deploymentRepository,
		participantRepository:  participantRepository,
		environmentRepository:  environmentRepository,
		decommissionRepository: decommissionRepository,
	}
}

func (this *RecordDeploymentUseCase) Execute(ctx context.Context, input RecordDeploymentInput) RecordDeploymentOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return RecordDeploymentOutput{Status: ParticipantNotFound}
	}

	if participant.Decommissioned {
		return RecordDeploymentOutput{Status: ParticipantDecommissioned}
	}

	if !this.participantRepository.HasContractForVersion(ctx, participant.ID, input.Version) {
		return RecordDeploymentOutput{Status: VersionNotFound}
	}

	environment, exists := this.environmentRepository.FindByName(ctx, input.Environment)
	if !exists {
		return RecordDeploymentOutput{Status: EnvironmentNotFound}
	}

	if this.decommissionRepository.IsDecommissionedIn(ctx, participant.ID, environment.ID) {
		return RecordDeploymentOutput{Status: ParticipantDecommissionedInEnvironment}
	}

	deployment := model.NewDeployment(participant, input.Version, environment)
	switch this.deploymentRepository.Insert(ctx, deployment) {
	case repository.DeploymentDecommissioned:
		return RecordDeploymentOutput{Status: ParticipantDecommissioned}
	case repository.DeploymentEnvironmentNotFound:
		return RecordDeploymentOutput{Status: EnvironmentNotFound}
	case repository.DeploymentDecommissionedInEnvironment:
		return RecordDeploymentOutput{Status: ParticipantDecommissionedInEnvironment}
	case repository.DeploymentInserted:
		if deployment.Rollback {
			return RecordDeploymentOutput{Status: DeploymentRolledBack}
		}
	}

	return RecordDeploymentOutput{Status: DeploymentRecorded}
}

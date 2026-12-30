package list_participant_deployments

import (
	"context"
	"slices"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

type ListParticipantDeploymentsStatus int

const (
	DeploymentsListed ListParticipantDeploymentsStatus = iota
	ParticipantNotFound
	EnvironmentNotFound
)

type ListParticipantDeploymentsInput struct {
	ParticipantName string
	EnvironmentID   null.Int
	Page            int64
}

type ListParticipantDeploymentsOutput struct {
	Status       ListParticipantDeploymentsStatus
	Header       *model.ParticipantHeader
	Environments []model.Environment
	Environment  *model.Environment
	Deployments  []model.Deployment
	Total        int
}

type ListParticipantDeploymentsUseCase struct {
	participantHeaderRepository      *repository.ParticipantHeaderRepository
	participantDeploymentsRepository *repository.ParticipantDeploymentsRepository
	environmentRepository            *repository.EnvironmentRepository
}

func NewListParticipantDeploymentsUseCase(
	participantHeaderRepository *repository.ParticipantHeaderRepository,
	participantDeploymentsRepository *repository.ParticipantDeploymentsRepository,
	environmentRepository *repository.EnvironmentRepository,
) *ListParticipantDeploymentsUseCase {
	return &ListParticipantDeploymentsUseCase{
		participantHeaderRepository:      participantHeaderRepository,
		participantDeploymentsRepository: participantDeploymentsRepository,
		environmentRepository:            environmentRepository,
	}
}

func (this *ListParticipantDeploymentsUseCase) Execute(
	ctx context.Context,
	input ListParticipantDeploymentsInput,
) ListParticipantDeploymentsOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.ParticipantName)
	if !found {
		return ListParticipantDeploymentsOutput{Status: ParticipantNotFound}
	}

	output := ListParticipantDeploymentsOutput{
		Status:       DeploymentsListed,
		Header:       header,
		Environments: this.environmentRepository.List(ctx),
	}
	if input.EnvironmentID.Valid {
		index := slices.IndexFunc(output.Environments, func(environment model.Environment) bool {
			return environment.ID == input.EnvironmentID.Int64
		})
		if index < 0 {
			return ListParticipantDeploymentsOutput{Status: EnvironmentNotFound}
		}
		output.Environment = &output.Environments[index]
	}

	output.Deployments, output.Total = this.participantDeploymentsRepository.List(
		ctx,
		header.Participant.ID,
		input.EnvironmentID,
		pages.PageSize,
		pages.Offset(input.Page),
	)

	return output
}

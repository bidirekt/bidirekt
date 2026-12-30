package decommission_participant

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ReactivateParticipantStatus int

const (
	ParticipantReactivated ReactivateParticipantStatus = iota
	ReactivationPossible
	ReactivationParticipantNotFound
	DecommissionNotFound
)

type ReactivateParticipantInput struct {
	Participant    string
	DecommissionID int64
}

type ReactivateParticipantOutput struct {
	Status       ReactivateParticipantStatus
	Decommission *model.Decommission
}

type ReactivateParticipantUseCase struct {
	participantRepository  *repository.ParticipantRepository
	decommissionRepository *repository.DecommissionRepository
}

func NewReactivateParticipantUseCase(
	participantRepository *repository.ParticipantRepository,
	decommissionRepository *repository.DecommissionRepository,
) *ReactivateParticipantUseCase {
	return &ReactivateParticipantUseCase{participantRepository: participantRepository, decommissionRepository: decommissionRepository}
}

// FindReactivation answers the decommission that would be undone, and changes nothing.
func (this *ReactivateParticipantUseCase) FindReactivation(ctx context.Context, input ReactivateParticipantInput) ReactivateParticipantOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return ReactivateParticipantOutput{Status: ReactivationParticipantNotFound}
	}

	decommission, exists := this.decommissionRepository.Find(ctx, participant.ID, input.DecommissionID)
	if !exists {
		return ReactivateParticipantOutput{Status: DecommissionNotFound}
	}

	return ReactivateParticipantOutput{Status: ReactivationPossible, Decommission: decommission}
}

func (this *ReactivateParticipantUseCase) Execute(ctx context.Context, input ReactivateParticipantInput) ReactivateParticipantOutput {
	participant, exists := this.participantRepository.FindByName(ctx, input.Participant)
	if !exists {
		return ReactivateParticipantOutput{Status: ReactivationParticipantNotFound}
	}

	switch this.decommissionRepository.Reactivate(ctx, participant, input.DecommissionID) {
	case repository.ReactivationParticipantNotFound:
		return ReactivateParticipantOutput{Status: ReactivationParticipantNotFound}
	case repository.ReactivationDecommissionNotFound:
		return ReactivateParticipantOutput{Status: DecommissionNotFound}
	}

	return ReactivateParticipantOutput{Status: ParticipantReactivated}
}

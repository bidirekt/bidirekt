package create_participant

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type CreateParticipantStatus int

const (
	ParticipantCreated CreateParticipantStatus = iota
	ParticipantNameInvalid
	ParticipantAlreadyExists
	ParticipantNameReserved
)

type CreateParticipantInput struct {
	Participant string
}

// Message says why the name was refused when the Status is ParticipantNameInvalid or ParticipantNameReserved.
type CreateParticipantOutput struct {
	Status  CreateParticipantStatus
	Message string
}

type CreateParticipantUseCase struct {
	participantRepository *repository.ParticipantRepository
	reservedNames         []repository.ReservedNames
}

func NewCreateParticipantUseCase(participantRepository *repository.ParticipantRepository, reservedNames []repository.ReservedNames) *CreateParticipantUseCase {
	return &CreateParticipantUseCase{participantRepository: participantRepository, reservedNames: reservedNames}
}

func (this *CreateParticipantUseCase) Execute(ctx context.Context, input CreateParticipantInput) CreateParticipantOutput {
	if err := validations.ParticipantName(input.Participant); err != nil {
		return CreateParticipantOutput{Status: ParticipantNameInvalid, Message: "participant name " + err.Error()}
	}

	if input.Participant == newParticipantSegment {
		return CreateParticipantOutput{Status: ParticipantNameReserved, Message: fmt.Sprintf("%q is reserved for the create participant page; pick another participant name", input.Participant)}
	}

	result := this.participantRepository.Create(ctx, model.NewParticipant(input.Participant), this.reservedNames)

	switch result.Outcome {
	case repository.ParticipantExists:
		return CreateParticipantOutput{Status: ParticipantAlreadyExists}
	case repository.ParticipantNameReserved:
		return CreateParticipantOutput{Status: ParticipantNameReserved, Message: result.Message}
	default:
		return CreateParticipantOutput{Status: ParticipantCreated}
	}
}

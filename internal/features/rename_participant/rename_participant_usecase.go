package rename_participant

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type RenameParticipantStatus int

const (
	ParticipantRenamed RenameParticipantStatus = iota
	RenamePossible
	ParticipantNotFound
	ParticipantAlreadyPublished
	NewNameInvalid
	NewNameIsCurrent
	NewNameReserved
	NewNameTaken
)

type RenameParticipantInput struct {
	Participant string
	NewName     string
}

// Message says why the new name was refused when the Status is NewNameInvalid or NewNameReserved.
type RenameParticipantOutput struct {
	Status  RenameParticipantStatus
	Message string
}

type RenameParticipantUseCase struct {
	participantRepository *repository.ParticipantRepository
	reservedNames         []repository.ReservedNames
}

func NewRenameParticipantUseCase(participantRepository *repository.ParticipantRepository, reservedNames []repository.ReservedNames) *RenameParticipantUseCase {
	return &RenameParticipantUseCase{participantRepository: participantRepository, reservedNames: reservedNames}
}

// FindParticipant answers whether the participant can be renamed at all, whatever the new name.
func (this *RenameParticipantUseCase) FindParticipant(ctx context.Context, name string) RenameParticipantOutput {
	_, output := this.findRenameable(ctx, name)

	return output
}

// FindRename answers whether the participant can take the new name, and renames nothing.
func (this *RenameParticipantUseCase) FindRename(ctx context.Context, input RenameParticipantInput) RenameParticipantOutput {
	_, output := this.findRename(ctx, input)

	return output
}

func (this *RenameParticipantUseCase) Execute(ctx context.Context, input RenameParticipantInput) RenameParticipantOutput {
	participant, output := this.findRename(ctx, input)
	if output.Status != RenamePossible {
		return output
	}

	result := this.participantRepository.Rename(ctx, participant, input.NewName, this.reservedNames)

	switch result.Outcome {
	case repository.RenameParticipantNotFound:
		return RenameParticipantOutput{Status: ParticipantNotFound}
	case repository.RenameParticipantPublished:
		return RenameParticipantOutput{Status: ParticipantAlreadyPublished}
	case repository.RenameParticipantNameReserved:
		return RenameParticipantOutput{Status: NewNameReserved, Message: result.Message}
	case repository.RenameParticipantNameTaken:
		return RenameParticipantOutput{Status: NewNameTaken}
	}

	return RenameParticipantOutput{Status: ParticipantRenamed}
}

func (this *RenameParticipantUseCase) findRenameable(ctx context.Context, name string) (*model.Participant, RenameParticipantOutput) {
	participant, exists := this.participantRepository.FindByName(ctx, name)
	if !exists {
		return nil, RenameParticipantOutput{Status: ParticipantNotFound}
	}

	if this.participantRepository.HasPublished(ctx, participant.ID) {
		return nil, RenameParticipantOutput{Status: ParticipantAlreadyPublished}
	}

	return participant, RenameParticipantOutput{Status: RenamePossible}
}

func (this *RenameParticipantUseCase) findRename(ctx context.Context, input RenameParticipantInput) (*model.Participant, RenameParticipantOutput) {
	participant, output := this.findRenameable(ctx, input.Participant)
	if output.Status != RenamePossible {
		return nil, output
	}

	if input.NewName == input.Participant {
		return nil, RenameParticipantOutput{Status: NewNameIsCurrent}
	}

	if err := validations.ParticipantName(input.NewName); err != nil {
		return nil, RenameParticipantOutput{Status: NewNameInvalid, Message: "participant name " + err.Error()}
	}

	if err := validations.UnreservedParticipantName(input.NewName); err != nil {
		return nil, RenameParticipantOutput{Status: NewNameReserved, Message: err.Error()}
	}

	if message, isReserved := this.participantRepository.ReservedNameMessage(ctx, input.NewName, this.reservedNames); isReserved {
		return nil, RenameParticipantOutput{Status: NewNameReserved, Message: message}
	}

	if _, taken := this.participantRepository.FindByName(ctx, input.NewName); taken {
		return nil, RenameParticipantOutput{Status: NewNameTaken}
	}

	return participant, output
}

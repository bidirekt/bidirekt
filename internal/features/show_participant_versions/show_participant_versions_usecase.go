package show_participant_versions

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ShowParticipantVersionsStatus int

const (
	ParticipantVersionsFound ShowParticipantVersionsStatus = iota
	ParticipantVersionsParticipantNotFound
)

type ShowParticipantVersionsInput struct {
	Name string
	Page int64
}

type ShowParticipantVersionsOutput struct {
	Status   ShowParticipantVersionsStatus
	Header   *model.ParticipantHeader
	Versions []model.PublishedVersion
	Total    int
}

type ShowParticipantVersionsUseCase struct {
	participantHeaderRepository   *repository.ParticipantHeaderRepository
	participantVersionsRepository *repository.ParticipantVersionsRepository
}

func NewShowParticipantVersionsUseCase(
	participantHeaderRepository *repository.ParticipantHeaderRepository,
	participantVersionsRepository *repository.ParticipantVersionsRepository,
) *ShowParticipantVersionsUseCase {
	return &ShowParticipantVersionsUseCase{
		participantHeaderRepository:   participantHeaderRepository,
		participantVersionsRepository: participantVersionsRepository,
	}
}

func (this *ShowParticipantVersionsUseCase) Execute(ctx context.Context, input ShowParticipantVersionsInput) ShowParticipantVersionsOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.Name)
	if !found {
		return ShowParticipantVersionsOutput{Status: ParticipantVersionsParticipantNotFound}
	}

	versions, total := this.participantVersionsRepository.ListPublishedVersions(ctx, header.Participant.ID, pages.PageSize, pages.Offset(input.Page))

	return ShowParticipantVersionsOutput{
		Status:   ParticipantVersionsFound,
		Header:   header,
		Versions: versions,
		Total:    total,
	}
}

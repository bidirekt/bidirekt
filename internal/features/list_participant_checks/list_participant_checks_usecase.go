package list_participant_checks

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ListParticipantChecksStatus int

const (
	ParticipantChecksListed ListParticipantChecksStatus = iota
	ParticipantNotFound
)

type Tab string

const (
	TabAll     Tab = "all"
	TabBlocked Tab = "blocked"
)

var tabs = []Tab{TabAll, TabBlocked}

type ListParticipantChecksInput struct {
	Name string
	Tab  Tab
	Page int64
}

type ListParticipantChecksOutput struct {
	Status ListParticipantChecksStatus
	Header *model.ParticipantHeader
	Checks []ListedCheck
	Total  int
}

type ListedCheck struct {
	Check    model.CompatibilityCheck
	Breaking model.BlockingCounterparts
}

type ListParticipantChecksUseCase struct {
	participantHeaderRepository *repository.ParticipantHeaderRepository
	participantChecksRepository *repository.ParticipantChecksRepository
	compatibilityRepository     *repository.CompatibilityRepository
}

func NewListParticipantChecksUseCase(
	participantHeaderRepository *repository.ParticipantHeaderRepository,
	participantChecksRepository *repository.ParticipantChecksRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ListParticipantChecksUseCase {
	return &ListParticipantChecksUseCase{
		participantHeaderRepository: participantHeaderRepository,
		participantChecksRepository: participantChecksRepository,
		compatibilityRepository:     compatibilityRepository,
	}
}

func (this *ListParticipantChecksUseCase) Execute(ctx context.Context, input ListParticipantChecksInput) ListParticipantChecksOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.Name)
	if !found {
		return ListParticipantChecksOutput{Status: ParticipantNotFound}
	}

	checks, total := this.participantChecksRepository.ListChecks(
		ctx, header.Participant.ID, input.Tab == TabBlocked, pages.PageSize, pages.Offset(input.Page),
	)
	var blockedIDs []int64
	for _, check := range checks {
		if !check.Deployable {
			blockedIDs = append(blockedIDs, check.ID)
		}
	}

	breaking := this.compatibilityRepository.ListBreakingCounterparts(ctx, blockedIDs)

	listed := make([]ListedCheck, 0, len(checks))
	for _, check := range checks {
		listed = append(listed, ListedCheck{Check: check, Breaking: breaking[check.ID]})
	}

	return ListParticipantChecksOutput{Status: ParticipantChecksListed, Header: header, Checks: listed, Total: total}
}

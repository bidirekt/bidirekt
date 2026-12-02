package list_participant_checks

import (
	"context"
	"slices"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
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
	Breaking []string
}

type ListParticipantChecksUseCase struct {
	participantChecksRepository *repository.ParticipantChecksRepository
	compatibilityRepository     *repository.CompatibilityRepository
}

func NewListParticipantChecksUseCase(
	participantChecksRepository *repository.ParticipantChecksRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ListParticipantChecksUseCase {
	return &ListParticipantChecksUseCase{
		participantChecksRepository: participantChecksRepository,
		compatibilityRepository:     compatibilityRepository,
	}
}

func (this *ListParticipantChecksUseCase) Execute(ctx context.Context, input ListParticipantChecksInput) ListParticipantChecksOutput {
	header, found := this.participantChecksRepository.FindHeader(ctx, input.Name)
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

	var resultsByCheck map[int64][]model.CompatibilityCheckResult
	if len(blockedIDs) > 0 {
		resultsByCheck = this.compatibilityRepository.ListResultsOfChecks(ctx, blockedIDs)
	}

	listed := make([]ListedCheck, 0, len(checks))
	for _, check := range checks {
		var breaking []string
		for _, result := range resultsByCheck[check.ID] {
			if !result.Deployable {
				breaking = append(breaking, result.CounterpartName)
			}
		}
		slices.Sort(breaking)
		listed = append(listed, ListedCheck{Check: check, Breaking: breaking})
	}

	return ListParticipantChecksOutput{Status: ParticipantChecksListed, Header: header, Checks: listed, Total: total}
}

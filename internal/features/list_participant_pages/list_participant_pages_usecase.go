package list_participant_pages

import (
	"context"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ListParticipantPagesStatus int

const (
	ParticipantsListed ListParticipantPagesStatus = iota
)

type Tab string

const (
	TabAll            Tab = "all"
	TabNeverPublished Tab = "never-published"
)

var tabs = []Tab{TabAll, TabNeverPublished}

type ListParticipantPagesInput struct {
	Tab  Tab
	Name string
	Page int64
}

type ListParticipantPagesOutput struct {
	Status       ListParticipantPagesStatus
	Participants []*model.ParticipantListing
	Counts       map[Tab]int
	Total        int
}

type ListParticipantPagesUseCase struct {
	participantListingRepository *repository.ParticipantListingRepository
}

func NewListParticipantPagesUseCase(participantListingRepository *repository.ParticipantListingRepository) *ListParticipantPagesUseCase {
	return &ListParticipantPagesUseCase{participantListingRepository: participantListingRepository}
}

func (this *ListParticipantPagesUseCase) Execute(ctx context.Context, input ListParticipantPagesInput) ListParticipantPagesOutput {
	participants, all, neverPublished := this.participantListingRepository.List(
		ctx,
		strings.ToLower(input.Name),
		input.Tab == TabNeverPublished,
		pages.PageSize,
		pages.Offset(input.Page),
	)
	counts := map[Tab]int{TabAll: all, TabNeverPublished: neverPublished}

	return ListParticipantPagesOutput{Status: ParticipantsListed, Participants: participants, Counts: counts, Total: counts[input.Tab]}
}

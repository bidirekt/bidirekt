package show_participant_overview

import (
	"context"
	"slices"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

type ShowParticipantOverviewStatus int

const (
	ParticipantOverviewShown ShowParticipantOverviewStatus = iota
	ParticipantNotFound
)

type ShowParticipantOverviewInput struct {
	Name         string
	CallsPage    int64
	CalledByPage int64
}

type Provider struct {
	model.DeclaredProvider
	URL string
}

type ShowParticipantOverviewOutput struct {
	Status        ShowParticipantOverviewStatus
	Header        *model.ParticipantHeader
	States        []model.VersionState
	Breaking      map[int64][]string
	Links         []repository.Link
	Calls         []Provider
	CallsTotal    int
	CalledBy      []string
	CalledByTotal int
}

type ShowParticipantOverviewUseCase struct {
	participantOverviewRepository *repository.ParticipantOverviewRepository
	versionStateRepository        *repository.VersionStateRepository
	compatibilityRepository       *repository.CompatibilityRepository
	protocolLinks                 *repository.ProtocolLinks
}

func NewShowParticipantOverviewUseCase(
	participantOverviewRepository *repository.ParticipantOverviewRepository,
	versionStateRepository *repository.VersionStateRepository,
	compatibilityRepository *repository.CompatibilityRepository,
	protocolLinks *repository.ProtocolLinks,
) *ShowParticipantOverviewUseCase {
	return &ShowParticipantOverviewUseCase{
		participantOverviewRepository: participantOverviewRepository,
		versionStateRepository:        versionStateRepository,
		compatibilityRepository:       compatibilityRepository,
		protocolLinks:                 protocolLinks,
	}
}

func (this *ShowParticipantOverviewUseCase) Execute(ctx context.Context, input ShowParticipantOverviewInput) ShowParticipantOverviewOutput {
	header, found := this.participantOverviewRepository.FindHeader(ctx, input.Name)
	if !found {
		return ShowParticipantOverviewOutput{Status: ParticipantNotFound}
	}

	output := ShowParticipantOverviewOutput{Status: ParticipantOverviewShown, Header: header}
	if header.LatestVersion.Valid {
		output.States = this.versionStateRepository.ListVersionStates(ctx, header.Participant.ID, header.LatestVersion.String)
		output.Breaking = this.breakingOf(ctx, output.States)
		output.Links = this.protocolLinks.ParticipantLinks(ctx, header.Participant.ID)
	}

	providers, callsTotal := this.participantOverviewRepository.ListCalls(ctx, header.Participant.ID, pages.PageSize, pages.Offset(input.CallsPage))
	for _, provider := range providers {
		listed := Provider{DeclaredProvider: provider}
		if !provider.Registered {
			listed.URL, _ = this.protocolLinks.CounterpartURL(ctx, provider.Name)
		}
		output.Calls = append(output.Calls, listed)
	}
	output.CallsTotal = callsTotal
	output.CalledBy, output.CalledByTotal = this.participantOverviewRepository.ListCalledBy(
		ctx, header.Participant.ID, pages.PageSize, pages.Offset(input.CalledByPage),
	)

	return output
}

func (this *ShowParticipantOverviewUseCase) breakingOf(ctx context.Context, states []model.VersionState) map[int64][]string {
	var blockedIDs []int64
	for _, state := range states {
		if state.ToCellState() == model.CellBlocked {
			blockedIDs = append(blockedIDs, state.LatestCheck.ID)
		}
	}

	breaking := make(map[int64][]string, len(blockedIDs))
	if len(blockedIDs) == 0 {
		return breaking
	}

	for checkID, results := range this.compatibilityRepository.ListResultsOfChecks(ctx, blockedIDs) {
		for _, result := range results {
			if !result.Deployable {
				breaking[checkID] = append(breaking[checkID], result.CounterpartName)
			}
		}
		slices.Sort(breaking[checkID])
	}

	return breaking
}

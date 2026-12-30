package show_participant_overview

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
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
	Decommissions []model.Decommission
	Breaking      map[int64]model.BlockingCounterparts
	Links         []repository.Link
	Calls         []Provider
	CallsTotal    int
	CalledBy      []string
	CalledByTotal int
}

type ShowParticipantOverviewUseCase struct {
	participantHeaderRepository   *repository.ParticipantHeaderRepository
	participantOverviewRepository *repository.ParticipantOverviewRepository
	versionStateRepository        *repository.VersionStateRepository
	decommissionRepository        *repository.DecommissionRepository
	compatibilityRepository       *repository.CompatibilityRepository
	protocolLinks                 *repository.ProtocolLinks
}

func NewShowParticipantOverviewUseCase(
	participantHeaderRepository *repository.ParticipantHeaderRepository,
	participantOverviewRepository *repository.ParticipantOverviewRepository,
	versionStateRepository *repository.VersionStateRepository,
	decommissionRepository *repository.DecommissionRepository,
	compatibilityRepository *repository.CompatibilityRepository,
	protocolLinks *repository.ProtocolLinks,
) *ShowParticipantOverviewUseCase {
	return &ShowParticipantOverviewUseCase{
		participantHeaderRepository:   participantHeaderRepository,
		participantOverviewRepository: participantOverviewRepository,
		versionStateRepository:        versionStateRepository,
		decommissionRepository:        decommissionRepository,
		compatibilityRepository:       compatibilityRepository,
		protocolLinks:                 protocolLinks,
	}
}

func (this *ShowParticipantOverviewUseCase) Execute(ctx context.Context, input ShowParticipantOverviewInput) ShowParticipantOverviewOutput {
	header, found := this.participantHeaderRepository.Find(ctx, input.Name)
	if !found {
		return ShowParticipantOverviewOutput{Status: ParticipantNotFound}
	}

	output := ShowParticipantOverviewOutput{Status: ParticipantOverviewShown, Header: header}
	if header.LatestVersion.Valid {
		output.States = this.versionStateRepository.ListVersionStates(ctx, header.Participant.ID, header.LatestVersion.String)
		output.Decommissions = this.decommissionRepository.List(ctx, header.Participant.ID)
		output.Breaking = this.breakingOf(ctx, output.States)
		output.Links = this.protocolLinks.ParticipantLinks(ctx, header.Participant.ID)
	}

	providers := this.participantOverviewRepository.ListCalls(ctx, header.Participant.ID, pages.PageSize, pages.Offset(input.CallsPage))
	var unregistered []string
	for _, provider := range providers {
		if !provider.Registered {
			unregistered = append(unregistered, provider.Name)
		}
	}
	urls := this.protocolLinks.CounterpartURLs(ctx, unregistered)
	for _, provider := range providers {
		output.Calls = append(output.Calls, Provider{DeclaredProvider: provider, URL: urls[provider.Name]})
	}
	output.CallsTotal = header.Calls
	output.CalledBy = this.participantOverviewRepository.ListCalledBy(ctx, header.Participant.ID, pages.PageSize, pages.Offset(input.CalledByPage))
	output.CalledByTotal = header.CalledBy

	return output
}

func (this *ShowParticipantOverviewUseCase) breakingOf(ctx context.Context, states []model.VersionState) map[int64]model.BlockingCounterparts {
	var blockedIDs []int64
	for _, state := range states {
		if state.ToCellState() == model.CellBlocked {
			blockedIDs = append(blockedIDs, state.LatestCheck.ID)
		}
	}

	return this.compatibilityRepository.ListBreakingCounterparts(ctx, blockedIDs)
}

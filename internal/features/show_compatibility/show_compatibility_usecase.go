package show_compatibility

import (
	"context"

	"github.com/bidirekt/broker/internal/components/breakreport"
	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

type ShowCompatibilityStatus int

const (
	CompatibilityShown ShowCompatibilityStatus = iota
	NoParticipants
	ParticipantNotFound
)

const versionsPageSize = 5

type ShowCompatibilityInput struct {
	Participant      string
	ParticipantGiven bool
	Page             int64
}

type ReportedCheck struct {
	Check  model.CompatibilityCheck
	Report breakreport.Report
}

type ShowCompatibilityOutput struct {
	Status        ShowCompatibilityStatus
	Participants  []string
	Participant   *model.Participant
	Environments  []model.Environment
	Versions      []model.PublishedVersion
	VersionsTotal int
	Checks        []ReportedCheck
}

type ShowCompatibilityUseCase struct {
	participantRepository       *repository.ParticipantRepository
	compatibilityPageRepository *repository.CompatibilityPageRepository
	compatibilityRepository     *repository.CompatibilityRepository
	reportReader                *breakreport.Reader
}

func NewShowCompatibilityUseCase(
	participantRepository *repository.ParticipantRepository,
	compatibilityPageRepository *repository.CompatibilityPageRepository,
	compatibilityRepository *repository.CompatibilityRepository,
	reportReader *breakreport.Reader,
) *ShowCompatibilityUseCase {
	return &ShowCompatibilityUseCase{
		participantRepository:       participantRepository,
		compatibilityPageRepository: compatibilityPageRepository,
		compatibilityRepository:     compatibilityRepository,
		reportReader:                reportReader,
	}
}

func (this *ShowCompatibilityUseCase) Execute(ctx context.Context, input ShowCompatibilityInput) ShowCompatibilityOutput {
	participants := this.participantRepository.ListNames(ctx)
	if len(participants) == 0 && !input.ParticipantGiven {
		return ShowCompatibilityOutput{Status: NoParticipants, Participants: participants}
	}

	name := input.Participant
	if !input.ParticipantGiven {
		name = participants[0]
	}

	participant, found := this.compatibilityPageRepository.FindParticipant(ctx, name)
	if !found {
		return ShowCompatibilityOutput{Status: ParticipantNotFound}
	}

	versions, versionsTotal := this.compatibilityPageRepository.ListVersions(
		ctx, participant.ID, versionsPageSize, pages.OffsetOfSize(input.Page, versionsPageSize),
	)
	environments := this.compatibilityPageRepository.ListEnvironments(ctx)

	output := ShowCompatibilityOutput{
		Status:        CompatibilityShown,
		Participants:  participants,
		Participant:   participant,
		Environments:  environments,
		Versions:      versions,
		VersionsTotal: versionsTotal,
	}
	if len(versions) > 0 && len(environments) > 0 {
		output.Checks = this.listReportedChecks(ctx, participant.ID, versions)
	}

	return output
}

func (this *ShowCompatibilityUseCase) listReportedChecks(ctx context.Context, participantID int64, versions []model.PublishedVersion) []ReportedCheck {
	versionNames := make([]string, 0, len(versions))
	for _, version := range versions {
		versionNames = append(versionNames, version.Version)
	}

	checks := this.compatibilityPageRepository.ListLatestChecks(ctx, participantID, versionNames)
	checkIDs := make([]int64, 0, len(checks))
	for _, check := range checks {
		checkIDs = append(checkIDs, check.ID)
	}
	resultsByCheck := this.compatibilityRepository.ListResultsOfChecks(ctx, checkIDs)

	reported := make([]ReportedCheck, 0, len(checks))
	for _, check := range checks {
		reported = append(reported, ReportedCheck{
			Check:  check,
			Report: this.reportReader.FromStoredCheck(check, resultsByCheck[check.ID]),
		})
	}

	return reported
}

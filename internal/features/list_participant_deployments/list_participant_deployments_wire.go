package list_participant_deployments

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	participantNameParam = "name"
	environmentParam     = "environment"
	pageParam            = "page"

	listParticipantDeploymentsTemplate = "list_participant_deployments.html"
)

type ListParticipantDeploymentsPage struct {
	Header         *model.ParticipantHeader
	ParticipantURL string
	ParticipantTab string
	Tabs           []pages.TabLink
	Environment    *model.Environment
	Deployments    []DeploymentRow
	Pager          pages.Pager
}

type DeploymentRow struct {
	Environment *model.Environment
	Version     string
	VersionURL  string
	Rollback    bool
	DeployedAt  time.Time
}

func newListParticipantDeploymentsPage(output ListParticipantDeploymentsOutput, pager pages.Pager) ListParticipantDeploymentsPage {
	participantName := output.Header.Participant.Name
	page := ListParticipantDeploymentsPage{
		Header:         output.Header,
		ParticipantURL: participantURL(participantName),
		ParticipantTab: "deployments",
		Tabs:           []pages.TabLink{{Label: "All", URL: participantURL(participantName) + "/deployments", Current: output.Environment == nil}},
		Environment:    output.Environment,
		Deployments:    make([]DeploymentRow, 0, len(output.Deployments)),
		Pager:          pager,
	}
	for _, environment := range output.Environments {
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   environment.Name,
			URL:     participantURL(participantName) + "/deployments?" + environmentParam + "=" + strconv.FormatInt(environment.ID, 10),
			Current: output.Environment != nil && output.Environment.ID == environment.ID,
		})
	}
	for _, deployment := range output.Deployments {
		page.Deployments = append(page.Deployments, DeploymentRow{
			Environment: deployment.Environment,
			Version:     deployment.Version,
			VersionURL:  versionURL(participantName, deployment.Version),
			Rollback:    deployment.Rollback,
			DeployedAt:  deployment.DeployedAt,
		})
	}

	return page
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

func versionURL(participantName, version string) string {
	if version == "" || version == "." || version == ".." {
		return ""
	}

	return participantURL(participantName) + "/versions/" + url.PathEscape(version)
}

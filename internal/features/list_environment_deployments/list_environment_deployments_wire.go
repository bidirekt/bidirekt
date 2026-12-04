package list_environment_deployments

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	environmentIDParam = "id"
	nameParam          = "name"
	pageParam          = "page"

	listEnvironmentDeploymentsTemplate = "list_environment_deployments.html"
)

type ListEnvironmentDeploymentsPage struct {
	Header         *model.EnvironmentHeader
	Blocked        int
	BlockedURL     string
	EnvironmentURL string
	Name           string
	Deployments    []DeploymentRow
	Pager          pages.Pager
}

type DeploymentRow struct {
	ParticipantName string
	ParticipantURL  string
	Version         string
	VersionURL      string
	Rollback        bool
	DeployedAt      time.Time
}

func newListEnvironmentDeploymentsPage(
	input ListEnvironmentDeploymentsInput,
	output ListEnvironmentDeploymentsOutput,
	pager pages.Pager,
) ListEnvironmentDeploymentsPage {
	environmentID := strconv.FormatInt(output.Header.Environment.ID, 10)
	page := ListEnvironmentDeploymentsPage{
		Header:         output.Header,
		Blocked:        output.Blocked,
		BlockedURL:     "/compatibility?tab=blocked&environment=" + environmentID,
		EnvironmentURL: "/environments/" + environmentID,
		Name:           input.Name,
		Deployments:    make([]DeploymentRow, 0, len(output.Deployments)),
		Pager:          pager,
	}
	for _, deployment := range output.Deployments {
		page.Deployments = append(page.Deployments, DeploymentRow{
			ParticipantName: deployment.Participant.Name,
			ParticipantURL:  participantURL(deployment.Participant.Name),
			Version:         deployment.Version,
			VersionURL:      versionURL(deployment.Participant.Name, deployment.Version),
			Rollback:        deployment.Rollback,
			DeployedAt:      deployment.DeployedAt,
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

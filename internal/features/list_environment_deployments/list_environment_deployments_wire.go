package list_environment_deployments

import (
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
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
			ParticipantURL:  pages.HistoryParticipantURL(deployment.Participant),
			Version:         deployment.Version,
			VersionURL:      pages.HistoryVersionURL(deployment.Participant, deployment.Version, deployment.PublicationID),
			Rollback:        deployment.Rollback,
			DeployedAt:      deployment.DeployedAt,
		})
	}

	return page
}

const (
	EnvironmentDeploymentsListedMessage = "environment deployments listed"
	InvalidIDMessage                    = "invalid id"
	InvalidPageMessage                  = "invalid page"
	EnvironmentNotFoundMessage          = "environment not found"
	PageNotFoundMessage                 = "page not found"
)

type ListEnvironmentDeploymentsResponseBody struct {
	Message     string           `json:"message"`
	Environment EnvironmentBody  `json:"environment"`
	Blocked     int              `json:"blocked"`
	Name        string           `json:"name"`
	Deployments []DeploymentBody `json:"deployments"`
	Page        int64            `json:"page"`
	PageCount   int64            `json:"pageCount"`
	Total       int              `json:"total"`
}

type EnvironmentBody struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Running        int       `json:"running"`
	LastDeployedAt null.Time `json:"lastDeployedAt"`
	Deployments    int       `json:"deployments"`
	Checks         int       `json:"checks"`
}

type DeploymentBody struct {
	ID                 int64       `json:"id"`
	Participant        string      `json:"participant"`
	CurrentParticipant null.String `json:"currentParticipant"`
	Version            string      `json:"version"`
	PublicationID      null.Int    `json:"publicationId"`
	Rollback           bool        `json:"rollback"`
	DeployedAt         time.Time   `json:"deployedAt"`
}

func toListEnvironmentDeploymentsResponseBody(input ListEnvironmentDeploymentsInput, pageCount int64, output ListEnvironmentDeploymentsOutput) ListEnvironmentDeploymentsResponseBody {
	body := ListEnvironmentDeploymentsResponseBody{
		Message:     EnvironmentDeploymentsListedMessage,
		Environment: toEnvironmentBody(output.Header),
		Blocked:     output.Blocked,
		Name:        input.Name,
		Deployments: make([]DeploymentBody, 0, len(output.Deployments)),
		Page:        input.Page,
		PageCount:   pageCount,
		Total:       output.Total,
	}
	for _, deployment := range output.Deployments {
		body.Deployments = append(body.Deployments, DeploymentBody{
			ID:                 deployment.ID,
			Participant:        deployment.Participant.Name,
			CurrentParticipant: deployment.Participant.CurrentName,
			Version:            deployment.Version,
			PublicationID:      deployment.PublicationID,
			Rollback:           deployment.Rollback,
			DeployedAt:         deployment.DeployedAt,
		})
	}

	return body
}

func toEnvironmentBody(header *model.EnvironmentHeader) EnvironmentBody {
	return EnvironmentBody{
		ID:             header.Environment.ID,
		Name:           header.Environment.Name,
		Running:        header.Running,
		LastDeployedAt: header.LastDeployedAt,
		Deployments:    header.Deployments,
		Checks:         header.Checks,
	}
}

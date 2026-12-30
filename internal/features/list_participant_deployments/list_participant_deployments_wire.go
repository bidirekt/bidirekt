package list_participant_deployments

import (
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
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
	EnvironmentName string
	EnvironmentURL  string
	Version         string
	VersionURL      string
	Rollback        bool
	DeployedAt      time.Time
}

func newListParticipantDeploymentsPage(output ListParticipantDeploymentsOutput, pager pages.Pager) ListParticipantDeploymentsPage {
	participantName := output.Header.Participant.Name
	page := ListParticipantDeploymentsPage{
		Header:         output.Header,
		ParticipantURL: pages.ParticipantURL(participantName),
		ParticipantTab: "deployments",
		Tabs:           []pages.TabLink{{Label: "All", URL: pages.ParticipantURL(participantName) + "/deployments", Current: output.Environment == nil}},
		Environment:    output.Environment,
		Deployments:    make([]DeploymentRow, 0, len(output.Deployments)),
		Pager:          pager,
	}
	for _, environment := range output.Environments {
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   environment.Name,
			URL:     pages.ParticipantURL(participantName) + "/deployments?" + environmentParam + "=" + strconv.FormatInt(environment.ID, 10),
			Current: output.Environment != nil && output.Environment.ID == environment.ID,
		})
	}
	for _, deployment := range output.Deployments {
		page.Deployments = append(page.Deployments, DeploymentRow{
			EnvironmentName: deployment.Environment.Name,
			EnvironmentURL:  pages.HistoryEnvironmentURL(deployment.Environment),
			Version:         deployment.Version,
			VersionURL:      pages.HistoryVersionURL(deployment.Participant, deployment.Version, deployment.PublicationID),
			Rollback:        deployment.Rollback,
			DeployedAt:      deployment.DeployedAt,
		})
	}

	return page
}

const (
	ParticipantDeploymentsListedMessage = "participant deployments listed"
	InvalidNameMessage                  = "invalid name"
	InvalidEnvironmentMessage           = "invalid environment"
	InvalidPageMessage                  = "invalid page"
	ParticipantNotFoundMessage          = "participant not found"
	EnvironmentNotFoundMessage          = "environment not found"
	PageNotFoundMessage                 = "page not found"
)

type ListParticipantDeploymentsResponseBody struct {
	Message      string            `json:"message"`
	Participant  ParticipantBody   `json:"participant"`
	Environments []EnvironmentBody `json:"environments"`
	Environment  *EnvironmentBody  `json:"environment"`
	Deployments  []DeploymentBody  `json:"deployments"`
	Page         int64             `json:"page"`
	PageCount    int64             `json:"pageCount"`
	Total        int               `json:"total"`
}

type ParticipantBody struct {
	Name           string      `json:"name"`
	Decommissioned bool        `json:"decommissioned"`
	LatestVersion  null.String `json:"latestVersion"`
	PublishedAt    null.Time   `json:"publishedAt"`
	Calls          int         `json:"calls"`
	CalledBy       int         `json:"calledBy"`
	Environments   int         `json:"environments"`
	Versions       int         `json:"versions"`
	Deployments    int         `json:"deployments"`
	Checks         int         `json:"checks"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type HistoryEnvironmentBody struct {
	ID   null.Int `json:"id"`
	Name string   `json:"name"`
}

type DeploymentBody struct {
	ID            int64                  `json:"id"`
	Version       string                 `json:"version"`
	PublicationID null.Int               `json:"publicationId"`
	Environment   HistoryEnvironmentBody `json:"environment"`
	Rollback      bool                   `json:"rollback"`
	DeployedAt    time.Time              `json:"deployedAt"`
}

func toListParticipantDeploymentsResponseBody(page, pageCount int64, output ListParticipantDeploymentsOutput) ListParticipantDeploymentsResponseBody {
	header := output.Header
	body := ListParticipantDeploymentsResponseBody{
		Message: ParticipantDeploymentsListedMessage,
		Participant: ParticipantBody{
			Name:           header.Participant.Name,
			Decommissioned: header.Participant.Decommissioned,
			LatestVersion:  header.LatestVersion,
			PublishedAt:    header.PublishedAt,
			Calls:          header.Calls,
			CalledBy:       header.CalledBy,
			Environments:   header.Environments,
			Versions:       header.Versions,
			Deployments:    header.Deployments,
			Checks:         header.Checks,
		},
		Environments: make([]EnvironmentBody, 0, len(output.Environments)),
		Deployments:  make([]DeploymentBody, 0, len(output.Deployments)),
		Page:         page,
		PageCount:    pageCount,
		Total:        output.Total,
	}
	for _, environment := range output.Environments {
		body.Environments = append(body.Environments, EnvironmentBody{ID: environment.ID, Name: environment.Name})
	}
	if output.Environment != nil {
		body.Environment = &EnvironmentBody{ID: output.Environment.ID, Name: output.Environment.Name}
	}
	for _, deployment := range output.Deployments {
		body.Deployments = append(body.Deployments, DeploymentBody{
			ID:            deployment.ID,
			Version:       deployment.Version,
			PublicationID: deployment.PublicationID,
			Environment:   HistoryEnvironmentBody{ID: deployment.Environment.ID, Name: deployment.Environment.Name},
			Rollback:      deployment.Rollback,
			DeployedAt:    deployment.DeployedAt,
		})
	}

	return body
}

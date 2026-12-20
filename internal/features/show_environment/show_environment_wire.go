package show_environment

import (
	"net/url"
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

	showEnvironmentTemplate = "show_environment.html"
)

type ShowEnvironmentPage struct {
	Header         *model.EnvironmentHeader
	Blocked        int
	BlockedURL     string
	EnvironmentURL string
	Name           string
	Running        []RunningRow
	Pager          pages.Pager
}

type RunningRow struct {
	ParticipantName string
	ParticipantURL  string
	Version         string
	VersionURL      string
	DeployedAt      time.Time
}

func newShowEnvironmentPage(input ShowEnvironmentInput, output ShowEnvironmentOutput, pager pages.Pager) ShowEnvironmentPage {
	environmentID := strconv.FormatInt(output.Header.Environment.ID, 10)
	page := ShowEnvironmentPage{
		Header:         output.Header,
		Blocked:        output.Blocked,
		BlockedURL:     "/compatibility?tab=blocked&environment=" + environmentID,
		EnvironmentURL: "/environments/" + environmentID,
		Name:           input.Name,
		Running:        make([]RunningRow, 0, len(output.Running)),
		Pager:          pager,
	}
	for _, deployment := range output.Running {
		page.Running = append(page.Running, RunningRow{
			ParticipantName: deployment.Participant.Name,
			ParticipantURL:  participantURL(deployment.Participant.Name),
			Version:         deployment.Version,
			VersionURL:      versionURL(deployment.Participant.Name, deployment.Version),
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

const (
	EnvironmentShownMessage    = "environment shown"
	InvalidIDMessage           = "invalid id"
	InvalidPageMessage         = "invalid page"
	EnvironmentNotFoundMessage = "environment not found"
	PageNotFoundMessage        = "page not found"
)

type ShowEnvironmentResponseBody struct {
	Message     string          `json:"message"`
	Environment EnvironmentBody `json:"environment"`
	Blocked     int             `json:"blocked"`
	Name        string          `json:"name"`
	Running     []RunningBody   `json:"running"`
	Page        int64           `json:"page"`
	PageCount   int64           `json:"pageCount"`
	Total       int             `json:"total"`
}

type EnvironmentBody struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Running        int       `json:"running"`
	LastDeployedAt null.Time `json:"lastDeployedAt"`
	Deployments    int       `json:"deployments"`
	Checks         int       `json:"checks"`
}

type RunningBody struct {
	Participant string    `json:"participant"`
	Version     string    `json:"version"`
	DeployedAt  time.Time `json:"deployedAt"`
}

func toShowEnvironmentResponseBody(input ShowEnvironmentInput, pageCount int64, output ShowEnvironmentOutput) ShowEnvironmentResponseBody {
	body := ShowEnvironmentResponseBody{
		Message:     EnvironmentShownMessage,
		Environment: toEnvironmentBody(output.Header),
		Blocked:     output.Blocked,
		Name:        input.Name,
		Running:     make([]RunningBody, 0, len(output.Running)),
		Page:        input.Page,
		PageCount:   pageCount,
		Total:       output.Total,
	}
	for _, deployment := range output.Running {
		body.Running = append(body.Running, RunningBody{Participant: deployment.Participant.Name, Version: deployment.Version, DeployedAt: deployment.DeployedAt})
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

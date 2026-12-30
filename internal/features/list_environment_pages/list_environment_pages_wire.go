package list_environment_pages

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/guregu/null"
)

const (
	pageParam = "page"

	listEnvironmentPagesTemplate = "list_environment_pages.html"
)

type ListEnvironmentPagesPage struct {
	Environments []EnvironmentRow
	Pager        pages.Pager
}

type EnvironmentRow struct {
	ID             int64
	Name           string
	Position       int
	Running        int
	LastDeployment *LastDeploymentRow
	IsFirst        bool
	IsLast         bool
}

type LastDeploymentRow struct {
	Participant    string
	ParticipantURL string
	DeployedAt     time.Time
}

func newListEnvironmentPagesPage(output ListEnvironmentPagesOutput, pager pages.Pager) ListEnvironmentPagesPage {
	page := ListEnvironmentPagesPage{Environments: make([]EnvironmentRow, 0, len(output.Environments)), Pager: pager}
	for index, environment := range output.Environments {
		item := pager.FirstItem + index
		row := EnvironmentRow{
			ID:       environment.ID,
			Name:     environment.Name,
			Position: item,
			Running:  environment.Running,
			IsFirst:  item == 1,
			IsLast:   item == output.Total,
		}
		if last := environment.LastDeployment; last != nil {
			row.LastDeployment = &LastDeploymentRow{
				Participant:    last.Participant.Name,
				ParticipantURL: pages.HistoryParticipantURL(last.Participant),
				DeployedAt:     last.DeployedAt,
			}
		}
		page.Environments = append(page.Environments, row)
	}

	return page
}

const (
	EnvironmentsListedMessage = "environments listed"
	InvalidPageMessage        = "invalid page"
	PageNotFoundMessage       = "page not found"
)

type ListEnvironmentPagesResponseBody struct {
	Message      string            `json:"message"`
	Environments []EnvironmentBody `json:"environments"`
	Page         int64             `json:"page"`
	PageCount    int64             `json:"pageCount"`
	Total        int               `json:"total"`
}

type EnvironmentBody struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Position       int                 `json:"position"`
	Running        int                 `json:"running"`
	LastDeployment *LastDeploymentBody `json:"lastDeployment"`
}

type LastDeploymentBody struct {
	Participant        string      `json:"participant"`
	CurrentParticipant null.String `json:"currentParticipant"`
	DeployedAt         time.Time   `json:"deployedAt"`
}

func toListEnvironmentPagesResponseBody(page, pageCount int64, output ListEnvironmentPagesOutput) ListEnvironmentPagesResponseBody {
	body := ListEnvironmentPagesResponseBody{
		Message:      EnvironmentsListedMessage,
		Environments: make([]EnvironmentBody, 0, len(output.Environments)),
		Page:         page,
		PageCount:    pageCount,
		Total:        output.Total,
	}
	for index, environment := range output.Environments {
		environmentBody := EnvironmentBody{
			ID:       environment.ID,
			Name:     environment.Name,
			Position: pages.Offset(page) + index + 1,
			Running:  environment.Running,
		}
		if last := environment.LastDeployment; last != nil {
			environmentBody.LastDeployment = &LastDeploymentBody{
				Participant:        last.Participant.Name,
				CurrentParticipant: last.Participant.CurrentName,
				DeployedAt:         last.DeployedAt,
			}
		}
		body.Environments = append(body.Environments, environmentBody)
	}

	return body
}

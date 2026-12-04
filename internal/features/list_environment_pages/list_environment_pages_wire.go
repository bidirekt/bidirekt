package list_environment_pages

import (
	"net/url"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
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
				ParticipantURL: participantURL(last.Participant.Name),
				DeployedAt:     last.DeployedAt,
			}
		}
		page.Environments = append(page.Environments, row)
	}

	return page
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

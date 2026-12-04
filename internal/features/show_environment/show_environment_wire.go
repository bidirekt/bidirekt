package show_environment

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
